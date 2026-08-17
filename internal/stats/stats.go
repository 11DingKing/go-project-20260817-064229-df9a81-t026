// Package stats computes structural statistics over cleaned automotive data:
// battery-electric (BEV) and plug-in hybrid (PHEV) registration shares,
// overall electrification penetration, and year-over-year growth rates.
package stats

import (
	"math"
	"sort"

	"evimpact/internal/dataparse"
)

// CountryStat is one country-year statistical observation.
type CountryStat struct {
	Country     string  `json:"country"`
	Year        int     `json:"year"`
	TotalReg    float64 `json:"total_reg"`
	BevShare    float64 `json:"bev_share"`
	PhevShare   float64 `json:"phev_share"`
	EvShare     float64 `json:"ev_share"`
	EvRegGrowth float64 `json:"ev_reg_growth"`
	TotalGrowth float64 `json:"total_growth"`
	EmpGrowth   float64 `json:"emp_growth"`
}

// Summary aggregates a country's baseline metrics for the simulation.
type Summary struct {
	Country      string  `json:"country"`
	BaseYear     int     `json:"base_year"`
	BaseEvShare  float64 `json:"base_ev_share"`
	BaseTotalReg float64 `json:"base_total_reg"`
	BaseProd     float64 `json:"base_prod"`
	BaseEmp      float64 `json:"base_emp"`
	BasePrice    float64 `json:"base_price"`
	CagrReg      float64 `json:"cagr_reg"`
}

// Result holds per-observation statistics and per-country summaries.
type Result struct {
	Observations []CountryStat `json:"observations"`
	Summaries    []Summary     `json:"summaries"`
}

// Compute produces statistics from a cleaned dataset.
func Compute(ds *dataparse.Dataset) (*Result, error) {
	grouped := groupByCountry(ds.Records)
	res := &Result{}

	for _, country := range sortedCountries(grouped) {
		obs := buildObs(grouped[country])
		res.Observations = append(res.Observations, obs...)
		if s := buildSummary(country, grouped[country], obs); s != nil {
			res.Summaries = append(res.Summaries, *s)
		}
	}
	return res, nil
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

func buildObs(rows []dataparse.Record) []CountryStat {
	sorted := make([]dataparse.Record, len(rows))
	copy(sorted, rows)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Year < sorted[j].Year })

	out := make([]CountryStat, 0, len(sorted))
	var prevTotal, prevEv, prevEmp float64
	for i, r := range sorted {
		ev := r.BevReg + r.PhevReg
		var bevShare, phevShare, evShare float64
		if r.TotalReg > 0 {
			bevShare = r.BevReg / r.TotalReg
			phevShare = r.PhevReg / r.TotalReg
			evShare = ev / r.TotalReg
		}
		var totalGrowth, evGrowth, empGrowth float64
		if i > 0 {
			if prevTotal > 0 {
				totalGrowth = (r.TotalReg - prevTotal) / prevTotal
			}
			if prevEv > 0 {
				evGrowth = (ev - prevEv) / prevEv
			}
			if prevEmp > 0 {
				empGrowth = (r.Employment - prevEmp) / prevEmp
			}
		}
		out = append(out, CountryStat{
			Country: r.Country, Year: r.Year, TotalReg: r.TotalReg,
			BevShare: round(bevShare, 6), PhevShare: round(phevShare, 6),
			EvShare: round(evShare, 6), EvRegGrowth: round(evGrowth, 6),
			TotalGrowth: round(totalGrowth, 6), EmpGrowth: round(empGrowth, 6),
		})
		prevTotal, prevEv, prevEmp = r.TotalReg, ev, r.Employment
	}
	return out
}

func buildSummary(country string, rows []dataparse.Record, obs []CountryStat) *Summary {
	if len(rows) == 0 {
		return nil
	}
	sorted := make([]dataparse.Record, len(rows))
	copy(sorted, rows)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Year < sorted[j].Year })
	base := sorted[len(sorted)-1]
	ev := base.BevReg + base.PhevReg
	var evShare float64
	if base.TotalReg > 0 {
		evShare = ev / base.TotalReg
	}
	cagr := 0.0
	if len(sorted) >= 2 && sorted[0].Year != base.Year && sorted[0].TotalReg > 0 {
		years := float64(base.Year - sorted[0].Year)
		cagr = math.Pow(base.TotalReg/sorted[0].TotalReg, 1.0/years) - 1
	}
	return &Summary{
		Country: country, BaseYear: base.Year,
		BaseEvShare:  round(evShare, 6),
		BaseTotalReg: base.TotalReg, BaseProd: base.DomesticProd,
		BaseEmp: base.Employment, BasePrice: base.EnergyPrice,
		CagrReg: round(cagr, 6),
	}
}

func round(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}
