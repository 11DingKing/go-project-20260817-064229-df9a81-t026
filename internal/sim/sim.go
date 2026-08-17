// Package sim runs scenario-based numerical simulation of electrification
// transition. Given baseline statistics and user-configured scenario parameters
// (penetration target, energy-cost elasticity, battery investment), it projects
// registration shares, production structure and employment change per country
// and year. A fixed random seed guarantees reproducible Monte-Carlo bands.
package sim

import (
	"math"
	"math/rand"
	"sort"

	"evimpact/internal/stats"
)

// Scenario holds user-configured simulation parameters.
type Scenario struct {
	// TargetPenetration is the EV share reached by EndYear (0..1).
	TargetPenetration float64 `json:"target_penetration"`
	// EnergyElasticity scales the effect of relative energy-price change on
	// EV adoption. Positive => higher prices raise adoption.
	EnergyElasticity float64 `json:"energy_elasticity"`
	// InvestmentUSD is the battery-project investment in USD.
	InvestmentUSD float64 `json:"investment_usd"`
	// StartYear is the first projection year (typically base+1).
	StartYear int `json:"start_year"`
	// EndYear is the final projection year.
	EndYear int `json:"end_year"`
	// Seed fixes the random stream for reproducible uncertainty bands.
	Seed int64 `json:"seed"`
	// MonteCarloRuns is the number of perturbed draws; 1 disables bands.
	MonteCarloRuns int `json:"monte_carlo_runs"`
	// EnergyPriceGrowth is the assumed annual energy-price growth rate.
	EnergyPriceGrowth float64 `json:"energy_price_growth"`
}

// Defaults applied when a field is zero/invalid.
func (s Scenario) defaults() Scenario {
	out := s
	if out.TargetPenetration <= 0 || out.TargetPenetration > 1 {
		out.TargetPenetration = 0.5
	}
	if out.EndYear <= out.StartYear {
		out.EndYear = out.StartYear + 5
	}
	if out.MonteCarloRuns < 1 {
		out.MonteCarloRuns = 1
	}
	if out.Seed == 0 {
		out.Seed = 42
	}
	if out.EnergyPriceGrowth == 0 {
		out.EnergyPriceGrowth = 0.03
	}
	return out
}

// constants for the structural model.
const (
	bevShareFloor   = 0.55   // BEV share of electrified sales at baseline
	bevShareCeiling = 0.9    // BEV share of electrified sales at end-year
	investProdEff   = 1e-11  // production capacity gained per USD invested
	jobsPerUSD      = 1.5e-5 // direct jobs created per USD invested
	iceDisplace     = 0.18   // fraction of ICE workforce displaced per unit lost share
	evCreate        = 0.13   // fraction of EV workforce created per unit gained share
	perturbScale    = 0.05   // +/- 5% perturbation in Monte-Carlo draws
)

// Row is one projected country-year observation.
type Row struct {
	Country   string  `json:"country"`
	Year      int     `json:"year"`
	TotalReg  float64 `json:"total_reg"`
	BevShare  float64 `json:"bev_share"`
	PhevShare float64 `json:"phev_share"`
	EvShare   float64 `json:"ev_share"`
	EvProd    float64 `json:"ev_prod"`
	TotalProd float64 `json:"total_prod"`
	Emp       float64 `json:"employment"`
	EmpChgPct float64 `json:"emp_change_pct"`
	BevLow    float64 `json:"bev_share_low"`
	BevHigh   float64 `json:"bev_share_high"`
}

// Result groups all projected rows and the scenario used.
type Result struct {
	Scenario Scenario `json:"scenario"`
	Rows     []Row    `json:"rows"`
}

// Run executes the simulation over the given statistical summaries.
func Run(summaries []stats.Summary, sc Scenario) (*Result, error) {
	sc = sc.defaults()
	res := &Result{Scenario: sc}

	for _, s := range summaries {
		rows := projectCountry(s, sc)
		res.Rows = append(res.Rows, rows...)
	}
	return res, nil
}

func projectCountry(s stats.Summary, sc Scenario) []Row {
	if s.BaseTotalReg <= 0 {
		return nil
	}
	span := sc.EndYear - sc.StartYear
	if span <= 0 {
		span = 1
	}
	rng := rand.New(rand.NewSource(sc.Seed + int64(hashCountry(s.Country))))
	out := make([]Row, 0, span+1)
	cagr := s.CagrReg
	if cagr == 0 || math.IsNaN(cagr) {
		cagr = 0.01
	}
	for y := sc.StartYear; y <= sc.EndYear; y++ {
		progress := float64(y-sc.StartYear) / float64(span)
		row := projectYear(s, sc, cagr, progress, y)
		if sc.MonteCarloRuns > 1 {
			row.BevLow, row.BevHigh = uncertaintyBand(s, sc, cagr, progress, y, rng)
		} else {
			row.BevLow, row.BevHigh = row.BevShare, row.BevShare
		}
		out = append(out, row)
	}
	return out
}

func projectYear(s stats.Summary, sc Scenario, cagr, progress float64, year int) Row {
	totalReg := s.BaseTotalReg * math.Pow(1+cagr, float64(year-s.BaseYear))
	progress = clamp(progress, 0, 1)

	evShare := s.BaseEvShare + (sc.TargetPenetration-s.BaseEvShare)*progress
	energyPrice := s.BasePrice * math.Pow(1+sc.EnergyPriceGrowth, float64(year-s.BaseYear))
	if s.BasePrice > 0 {
		energyFactor := 1 + sc.EnergyElasticity*(energyPrice-s.BasePrice)/s.BasePrice
		evShare *= energyFactor
	}
	evShare = clamp(evShare, 0, 1)

	bevShareOfEv := bevShareFloor + (bevShareCeiling-bevShareFloor)*progress
	bevShare := evShare * bevShareOfEv
	phevShare := evShare * (1 - bevShareOfEv)

	prodGrowth := sc.InvestmentUSD * investProdEff
	totalProd := s.BaseProd * math.Pow(1+prodGrowth, float64(year-s.BaseYear))
	if math.IsNaN(totalProd) {
		totalProd = s.BaseProd
	}
	evProd := totalProd * evShare

	shareDelta := evShare - s.BaseEvShare
	jobsLost := s.BaseEmp * math.Abs(shareDelta) * iceDisplace
	jobsGained := s.BaseEmp * math.Abs(shareDelta) * evCreate
	investJobs := sc.InvestmentUSD * jobsPerUSD
	emp := s.BaseEmp - jobsLost + jobsGained + investJobs*math.Pow(1+0.02, float64(year-s.BaseYear))
	empChg := 0.0
	if s.BaseEmp > 0 {
		empChg = (emp - s.BaseEmp) / s.BaseEmp
	}

	return Row{
		Country: s.Country, Year: year, TotalReg: round(totalReg),
		BevShare: round(bevShare), PhevShare: round(phevShare), EvShare: round(evShare),
		EvProd: round(evProd), TotalProd: round(totalProd),
		Emp: round(emp), EmpChgPct: round(empChg),
	}
}

func uncertaintyBand(s stats.Summary, sc Scenario, cagr, progress float64, year int, rng *rand.Rand) (float64, float64) {
	n := sc.MonteCarloRuns
	if n < 2 {
		r := projectYear(s, sc, cagr, progress, year)
		return r.BevShare, r.BevShare
	}
	samples := make([]float64, 0, n)
	for i := 0; i < n; i++ {
		pen := sc.TargetPenetration * (1 + perturbScale*(rng.Float64()*2-1))
		elas := sc.EnergyElasticity * (1 + perturbScale*(rng.Float64()*2-1))
		variant := sc
		variant.TargetPenetration = clamp(pen, 0, 1)
		variant.EnergyElasticity = elas
		row := projectYear(s, variant, cagr, progress, year)
		samples = append(samples, row.BevShare)
	}
	sort.Float64s(samples)
	lo := samples[int(math.Floor(float64(n)*0.05))]
	hi := samples[int(math.Ceil(float64(n)*0.95))-1]
	if lo > hi {
		lo, hi = hi, lo
	}
	return round(lo), round(hi)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

// hashCountry produces a stable per-country offset so each country draws from a
// different region of the seeded stream while remaining fully reproducible.
func hashCountry(s string) int64 {
	var h int64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= int64(s[i])
		h *= 1099511628211
	}
	if h < 0 {
		h = -h
	}
	return h
}
