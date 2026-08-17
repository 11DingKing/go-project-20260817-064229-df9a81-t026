// Package clean normalizes parsed records: deduplicates by country-year,
// imputes missing numeric values via per-country time interpolation, flags
// anomalies, and rejects rows that exceed the missing-value threshold or
// violate hard value bounds. Rejection is reported per row.
package clean

import (
	"fmt"
	"math"
	"sort"

	"evimpact/internal/dataparse"
)

// Bounds defines an inclusive valid range for a numeric field.
type Bounds struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Config governs the cleaning pipeline.
type Config struct {
	// MissingThreshold is the maximum fraction of numeric fields that may be
	// absent before a row is rejected. Must be in [0,1].
	MissingThreshold float64 `json:"missing_threshold"`
	// Bounds are inclusive per-field validity ranges. Values outside are
	// flagged; hard violations (NaN or below Min) reject the row.
	Bounds map[string]Bounds `json:"bounds"`
}

// DefaultConfig returns a conservative default configuration.
func DefaultConfig() Config {
	return Config{
		MissingThreshold: 0.5,
		Bounds: map[string]Bounds{
			"total_reg":     {Min: 0, Max: 6e7},
			"bev_reg":       {Min: 0, Max: 6e7},
			"phev_reg":      {Min: 0, Max: 6e7},
			"domestic_prod": {Min: 0, Max: 6e7},
			"energy_price":  {Min: 0, Max: 5},
			"employment":    {Min: 0, Max: 2e7},
		},
	}
}

// Issue is a non-fatal anomaly marker attached to a surviving record.
type Issue struct {
	Row     int    `json:"row"`
	Country string `json:"country"`
	Year    int    `json:"year"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Rejection describes a row removed during cleaning.
type Rejection struct {
	Row     int    `json:"row"`
	Country string `json:"country"`
	Year    int    `json:"year"`
	Reason  string `json:"reason"`
}

// Result bundles the cleaned dataset with anomaly issues and rejections.
type Result struct {
	Dataset    *dataparse.Dataset
	Issues     []Issue
	Rejections []Rejection
}

// Cleaner runs the cleaning pipeline over a dataset.
type Cleaner struct {
	cfg Config
}

// New returns a Cleaner using the given configuration.
func New(cfg Config) *Cleaner {
	if cfg.MissingThreshold <= 0 || cfg.MissingThreshold > 1 {
		cfg.MissingThreshold = 0.5
	}
	if cfg.Bounds == nil {
		cfg = DefaultConfig()
	}
	return &Cleaner{cfg: cfg}
}

// Clean runs deduplication, imputation, anomaly detection and rejection.
func (c *Cleaner) Clean(in *dataparse.Dataset) *Result {
	res := &Result{Dataset: &dataparse.Dataset{Unit: in.Unit}}

	grouped := groupByCountry(in.Records)
	for _, country := range sortedCountries(grouped) {
		rows := grouped[country]
		deduped, dups := dedup(rows)
		for _, d := range dups {
			res.Issues = append(res.Issues, Issue{
				Row: d.SourceRow, Country: d.Country, Year: d.Year,
				Field: "country,year", Message: "duplicate key; merged",
			})
		}
		sort.Slice(deduped, func(i, j int) bool { return deduped[i].Year < deduped[j].Year })
		imputed, impIssues := impute(deduped)
		res.Issues = append(res.Issues, impIssues...)

		for i := range imputed {
			rec := &imputed[i]
			if reject, reason := c.evaluate(rec); reject {
				res.Rejections = append(res.Rejections, Rejection{
					Row: rec.SourceRow, Country: rec.Country, Year: rec.Year, Reason: reason,
				})
				continue
			}
			c.flagAnomalies(rec, &res.Issues)
			res.Dataset.Records = append(res.Dataset.Records, *rec)
		}
	}
	return res
}

func groupByCountry(rows []dataparse.Record) map[string][]dataparse.Record {
	m := map[string][]dataparse.Record{}
	for _, r := range rows {
		m[r.Country] = append(m[r.Country], r)
	}
	return m
}

func sortedCountries(m map[string][]dataparse.Record) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// dedup merges records sharing a country-year key. For numeric fields present
// in both, the values are averaged; flags are unioned.
func dedup(rows []dataparse.Record) ([]dataparse.Record, []dataparse.Record) {
	byKey := map[int]*dataparse.Record{}
	var order []int
	var dups []dataparse.Record
	for i := range rows {
		r := rows[i]
		if existing, ok := byKey[r.Year]; ok {
			merge(existing, &r)
			dups = append(dups, r)
			continue
		}
		cp := r
		byKey[r.Year] = &cp
		order = append(order, r.Year)
	}
	sort.Ints(order)
	out := make([]dataparse.Record, 0, len(order))
	for _, y := range order {
		out = append(out, *byKey[y])
	}
	return out, dups
}

func merge(dst, src *dataparse.Record) {
	if dst.Present == nil {
		dst.Present = map[string]bool{}
	}
	for _, f := range dataparse.ColumnIndex {
		if !dataparse.IsNumeric(f) {
			continue
		}
		if src.Present[f] {
			if dst.Present[f] {
				old := dst.NumericFields()[f]
				merged := (old + src.NumericFields()[f]) / 2
				dst.SetField(f, merged)
			} else {
				dst.SetField(f, src.NumericFields()[f])
			}
		}
	}
	dst.Flags = append(dst.Flags, src.Flags...)
}

// impute fills missing numeric values using linear interpolation across years
// within a country, falling back to forward/backward fill at the edges.
func impute(rows []dataparse.Record) ([]dataparse.Record, []Issue) {
	if len(rows) == 0 {
		return rows, nil
	}
	var issues []Issue
	years := make([]int, len(rows))
	for i, r := range rows {
		years[i] = r.Year
	}
	for _, f := range dataparse.ColumnIndex {
		if !dataparse.IsNumeric(f) {
			continue
		}
		fillLinear(&rows, f, years, &issues)
	}
	return rows, issues
}

func fillLinear(rows *[]dataparse.Record, field string, years []int, issues *[]Issue) {
	// find anchor indices where field is present
	anchors := []int{}
	for i := range *rows {
		if (*rows)[i].Present[field] {
			anchors = append(anchors, i)
		}
	}
	if len(anchors) == 0 {
		return // nothing to impute from
	}
	for i := range *rows {
		if (*rows)[i].Present[field] {
			continue
		}
		val, method := interpolate(rows, field, years, anchors, i)
		(*rows)[i].SetField(field, val)
		*issues = append(*issues, Issue{
			Row: (*rows)[i].SourceRow, Country: (*rows)[i].Country, Year: (*rows)[i].Year,
			Field: field, Message: fmt.Sprintf("imputed via %s", method),
		})
	}
}

func interpolate(rows *[]dataparse.Record, field string, years []int, anchors []int, i int) (float64, string) {
	// before first anchor: forward fill from first anchor
	if i < anchors[0] {
		return rowsVal(rows, field, anchors[0]), "forward_fill"
	}
	// after last anchor: backward fill from last anchor
	if i > anchors[len(anchors)-1] {
		return rowsVal(rows, field, anchors[len(anchors)-1]), "backward_fill"
	}
	// between two anchors: linear interpolation
	lo, hi := anchors[0], anchors[len(anchors)-1]
	for k := 0; k < len(anchors)-1; k++ {
		if anchors[k] <= i && i <= anchors[k+1] {
			lo, hi = anchors[k], anchors[k+1]
			break
		}
	}
	if lo == hi {
		return rowsVal(rows, field, lo), "forward_fill"
	}
	y0, y1 := years[lo], years[hi]
	v0, v1 := rowsVal(rows, field, lo), rowsVal(rows, field, hi)
	if y1 == y0 {
		return v0, "forward_fill"
	}
	frac := float64(years[i]-y0) / float64(y1-y0)
	return v0 + (v1-v0)*frac, "linear_interpolation"
}

func rowsVal(rows *[]dataparse.Record, field string, i int) float64 {
	return (*rows)[i].NumericFields()[field]
}

// evaluate decides whether a record must be rejected.
func (c *Cleaner) evaluate(rec *dataparse.Record) (bool, string) {
	total, present := 0, 0
	for _, f := range dataparse.ColumnIndex {
		if !dataparse.IsNumeric(f) {
			continue
		}
		total++
		if rec.Present[f] || rec.NumericFields()[f] != 0 {
			present++
		}
	}
	missingFrac := 0.0
	if total > 0 {
		missingFrac = float64(total-present) / float64(total)
	}
	if missingFrac > c.cfg.MissingThreshold {
		return true, fmt.Sprintf("missing %.0f%% of numeric fields exceeds threshold %.0f%%", missingFrac*100, c.cfg.MissingThreshold*100)
	}
	for _, f := range dataparse.ColumnIndex {
		if !dataparse.IsNumeric(f) {
			continue
		}
		v := rec.NumericFields()[f]
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return true, fmt.Sprintf("field %s is not finite", f)
		}
		b, ok := c.cfg.Bounds[f]
		if ok && v < b.Min {
			return true, fmt.Sprintf("field %s value %g below min %g", f, v, b.Min)
		}
	}
	return false, ""
}

// flagAnomalies adds non-fatal flags for soft bound violations.
func (c *Cleaner) flagAnomalies(rec *dataparse.Record, issues *[]Issue) {
	for _, f := range dataparse.ColumnIndex {
		if !dataparse.IsNumeric(f) {
			continue
		}
		v := rec.NumericFields()[f]
		b, ok := c.cfg.Bounds[f]
		if !ok {
			continue
		}
		if v > b.Max {
			msg := fmt.Sprintf("field %s value %g exceeds max %g", f, v, b.Max)
			rec.Flags = append(rec.Flags, msg)
			*issues = append(*issues, Issue{
				Row: rec.SourceRow, Country: rec.Country, Year: rec.Year,
				Field: f, Message: msg,
			})
		}
	}
}
