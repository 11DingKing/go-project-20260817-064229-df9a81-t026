package dataparse

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseConfig controls CSV ingestion behavior.
type ParseConfig struct {
	Delimiter rune
}

// columnMeta ties a canonical field to its source column index and the unit
// multiplier required to express its value in the base unit (count or USD).
type columnMeta struct {
	index      int
	multiplier float64
}

// Parse reads CSV data and returns a Dataset plus per-row parse errors.
// Only a fatal reader failure returns a non-nil error; recoverable per-row
// problems are accumulated in the returned error slice.
func Parse(r io.Reader, cfg ParseConfig) (*Dataset, []ParseError, error) {
	if cfg.Delimiter == 0 {
		cfg.Delimiter = ','
	}
	reader := csv.NewReader(r)
	reader.Comma = cfg.Delimiter
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("reading header: %w", err)
	}
	cols, herrs := buildColumnMap(header)

	ds := &Dataset{Unit: "count"}
	var perrs []ParseError
	perrs = append(perrs, herrs...)

	rowNum := 1
	for {
		rec, err := reader.Read()
		rowNum++
		if err == io.EOF {
			break
		}
		if err != nil {
			perrs = append(perrs, ParseError{Row: rowNum, Column: "", Message: err.Error()})
			continue
		}
		record, rperrs := parseRow(rec, cols, rowNum)
		perrs = append(perrs, rperrs...)
		if record != nil {
			ds.Records = append(ds.Records, *record)
		}
	}
	return ds, perrs, nil
}

// buildColumnMap maps canonical field names to source columns, detecting unit
// suffixes such as "_k" (thousands) and "_m" (millions).
func buildColumnMap(header []string) (map[string]columnMeta, []ParseError) {
	cols := map[string]columnMeta{}
	var perrs []ParseError
	for i, h := range header {
		raw := strings.ToLower(strings.TrimSpace(h))
		canonical, mult := splitUnitSuffix(raw)
		for _, c := range ColumnIndex {
			if canonical == c {
				if _, dup := cols[c]; dup {
					perrs = append(perrs, ParseError{Row: 1, Column: c, Message: "duplicate column"})
					break
				}
				cols[c] = columnMeta{index: i, multiplier: mult}
				break
			}
		}
	}
	for _, req := range []string{"country", "year"} {
		if _, ok := cols[req]; !ok {
			perrs = append(perrs, ParseError{Row: 1, Column: req, Message: "required column missing"})
		}
	}
	return cols, perrs
}

// splitUnitSuffix separates a header token into its canonical name and the unit
// multiplier implied by an optional "_k"/"_m" suffix.
func splitUnitSuffix(h string) (string, float64) {
	switch {
	case strings.HasSuffix(h, "_k"):
		return strings.TrimSuffix(h, "_k"), 1e3
	case strings.HasSuffix(h, "_thousands"):
		return strings.TrimSuffix(h, "_thousands"), 1e3
	case strings.HasSuffix(h, "_m"):
		return strings.TrimSuffix(h, "_m"), 1e6
	case strings.HasSuffix(h, "_millions"):
		return strings.TrimSuffix(h, "_millions"), 1e6
	default:
		return h, 1
	}
}

// parseRow converts a raw CSV cell slice into a Record, recording per-cell
// errors. A row missing country or year yields nil with an error.
func parseRow(cells []string, cols map[string]columnMeta, rowNum int) (*Record, []ParseError) {
	var perrs []ParseError
	rec := &Record{SourceRow: rowNum, Present: map[string]bool{}}

	if meta, ok := cols["country"]; ok && meta.index < len(cells) {
		rec.Country = strings.TrimSpace(cells[meta.index])
		if rec.Country == "" {
			perrs = append(perrs, ParseError{Row: rowNum, Column: "country", Message: "empty country"})
		}
	}
	if meta, ok := cols["year"]; ok && meta.index < len(cells) {
		y, err := strconv.Atoi(strings.TrimSpace(cells[meta.index]))
		if err != nil {
			perrs = append(perrs, ParseError{Row: rowNum, Column: "year", Message: fmt.Sprintf("invalid year: %v", err)})
		} else {
			rec.Year = y
		}
	}

	for _, field := range []string{"total_reg", "bev_reg", "phev_reg", "domestic_prod", "energy_price", "employment"} {
		meta, ok := cols[field]
		if !ok {
			continue
		}
		if meta.index >= len(cells) {
			continue
		}
		cell := strings.TrimSpace(cells[meta.index])
		if cell == "" {
			continue // missing value; cleaning handles imputation
		}
		v, err := strconv.ParseFloat(cell, 64)
		if err != nil {
			perrs = append(perrs, ParseError{Row: rowNum, Column: field, Message: fmt.Sprintf("invalid number: %v", err)})
			continue
		}
		rec.SetField(field, v*meta.multiplier)
	}

	if rec.Country == "" || rec.Year == 0 {
		return nil, perrs
	}
	return rec, perrs
}
