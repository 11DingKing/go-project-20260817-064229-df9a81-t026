package stats

import (
	"math"
	"testing"

	"evimpact/internal/dataparse"
)

func dsOf(rs ...dataparse.Record) *dataparse.Dataset {
	return &dataparse.Dataset{Records: rs, Unit: "count"}
}

func rec(country string, year int, total, bev, phev, emp float64) dataparse.Record {
	return dataparse.Record{
		Country: country, Year: year, TotalReg: total, BevReg: bev,
		PhevReg: phev, Employment: emp,
		Present: map[string]bool{"total_reg": true, "bev_reg": true, "phev_reg": true, "employment": true},
	}
}

func TestStatsShares(t *testing.T) {
	ds := dsOf(rec("A", 2020, 1000, 100, 50, 200))
	res, err := Compute(ds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Observations) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(res.Observations))
	}
	o := res.Observations[0]
	if !approx(o.BevShare, 0.1) {
		t.Errorf("bev share = %f, want 0.1", o.BevShare)
	}
	if !approx(o.PhevShare, 0.05) {
		t.Errorf("phev share = %f, want 0.05", o.PhevShare)
	}
	if !approx(o.EvShare, 0.15) {
		t.Errorf("ev share = %f, want 0.15", o.EvShare)
	}
}

func TestStatsYoYGrowth(t *testing.T) {
	ds := dsOf(
		rec("A", 2019, 1000, 100, 50, 200),
		rec("A", 2020, 1500, 300, 100, 220),
	)
	res, _ := Compute(ds)
	o := res.Observations[1]
	if !approx(o.TotalGrowth, 0.5) {
		t.Errorf("total growth = %f, want 0.5", o.TotalGrowth)
	}
	if !approx(o.EvRegGrowth, 5.0/3.0) {
		t.Errorf("ev growth = %f, want %f", o.EvRegGrowth, 5.0/3.0)
	}
	if !approx(o.EmpGrowth, 0.1) {
		t.Errorf("emp growth = %f, want 0.1", o.EmpGrowth)
	}
	if res.Observations[0].TotalGrowth != 0 {
		t.Errorf("first obs total growth = %f, want 0", res.Observations[0].TotalGrowth)
	}
}

func TestStatsSummary(t *testing.T) {
	r1 := rec("A", 2018, 1000, 50, 50, 200)
	r1.DomesticProd, r1.EnergyPrice = 2000, 0.5
	r1.Present["domestic_prod"], r1.Present["energy_price"] = true, true
	r2 := rec("A", 2020, 1210, 200, 100, 220)
	r2.DomesticProd, r2.EnergyPrice = 2420, 0.55
	r2.Present["domestic_prod"], r2.Present["energy_price"] = true, true
	ds := dsOf(r1, r2)
	res, _ := Compute(ds)
	if len(res.Summaries) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(res.Summaries))
	}
	s := res.Summaries[0]
	if s.BaseYear != 2020 {
		t.Errorf("base year = %d, want 2020", s.BaseYear)
	}
	if !approx(s.BaseEvShare, 300.0/1210.0) {
		t.Errorf("base ev share = %f", s.BaseEvShare)
	}
	wantCagr := math.Pow(1.21, 0.5) - 1
	if math.Abs(s.CagrReg-wantCagr) > 1e-6 {
		t.Errorf("cagr = %f, want %f", s.CagrReg, wantCagr)
	}
}

func TestStatsZeroTotalReg(t *testing.T) {
	ds := dsOf(rec("A", 2020, 0, 0, 0, 200))
	res, err := Compute(ds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Observations[0].BevShare != 0 || res.Observations[0].EvShare != 0 {
		t.Errorf("zero total reg should yield zero shares, got %+v", res.Observations[0])
	}
}

func approx(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}
