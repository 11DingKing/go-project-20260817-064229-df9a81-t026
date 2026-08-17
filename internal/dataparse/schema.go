// Package dataparse defines the canonical data model and CSV ingestion for the
// electrification impact tool. It converts structured tabular input into typed
// records while collecting per-row parse errors so that cleaning can proceed on
// the rows that did parse.
package dataparse

import "fmt"

// Record is a single country-year observation after parsing.
type Record struct {
	Country      string  `json:"country"`
	Year         int     `json:"year"`
	TotalReg     float64 `json:"total_reg"`
	BevReg       float64 `json:"bev_reg"`
	PhevReg      float64 `json:"phev_reg"`
	DomesticProd float64 `json:"domestic_prod"`
	EnergyPrice  float64 `json:"energy_price"`
	Employment   float64 `json:"employment"`

	// Present records which numeric fields had a non-empty source value.
	Present map[string]bool `json:"-"`

	// SourceRow is the 1-based source file row (header is row 1).
	SourceRow int `json:"source_row"`

	// Flags holds anomaly markers added during cleaning.
	Flags []string `json:"flags,omitempty"`
}

// NumericFields returns the canonical numeric field names with their values.
func (r Record) NumericFields() map[string]float64 {
	return map[string]float64{
		"total_reg":     r.TotalReg,
		"bev_reg":       r.BevReg,
		"phev_reg":      r.PhevReg,
		"domestic_prod": r.DomesticProd,
		"energy_price":  r.EnergyPrice,
		"employment":    r.Employment,
	}
}

// SetField assigns a numeric value to the named field and marks it present.
func (r *Record) SetField(name string, v float64) {
	switch name {
	case "total_reg":
		r.TotalReg = v
	case "bev_reg":
		r.BevReg = v
	case "phev_reg":
		r.PhevReg = v
	case "domestic_prod":
		r.DomesticProd = v
	case "energy_price":
		r.EnergyPrice = v
	case "employment":
		r.Employment = v
	}
	if r.Present == nil {
		r.Present = make(map[string]bool)
	}
	r.Present[name] = true
}

// Dataset is a collection of records plus normalization metadata.
type Dataset struct {
	Records []Record `json:"records"`
	Unit    string   `json:"unit"`
}

// ParseError describes a problem found while parsing a single row or header.
type ParseError struct {
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

func (e ParseError) Error() string {
	return fmt.Sprintf("row %d column %q: %s", e.Row, e.Column, e.Message)
}

// ColumnIndex is the canonical set of recognized CSV columns.
var ColumnIndex = []string{
	"country", "year", "total_reg", "bev_reg",
	"phev_reg", "domestic_prod", "energy_price", "employment",
}

// numericColumns is the subset of columns carrying numeric data.
var numericColumns = []string{
	"total_reg", "bev_reg", "phev_reg",
	"domestic_prod", "energy_price", "employment",
}

// IsNumeric reports whether a canonical column holds numeric data.
func IsNumeric(col string) bool {
	for _, c := range numericColumns {
		if c == col {
			return true
		}
	}
	return false
}
