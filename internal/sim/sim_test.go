package sim

import (
	"math"
	"testing"

	"evimpact/internal/stats"
)

func summaries() []stats.Summary {
	return []stats.Summary{{
		Country: "Test", BaseYear: 2020, BaseEvShare: 0.1,
		BaseTotalReg: 1000000, BaseProd: 1200000, BaseEmp: 100000, BasePrice: 0.5,
		CagrReg: 0.02,
	}}
}

func baseScenario() Scenario {
	return Scenario{
		TargetPenetration: 0.5, EnergyElasticity: 0.1, InvestmentUSD: 1e9,
		StartYear: 2021, EndYear: 2025, Seed: 42, MonteCarloRuns: 200,
		EnergyPriceGrowth: 0.03,
	}
}

func TestSimReproducible(t *testing.T) {
	sc := baseScenario()
	r1, err := Run(summaries(), sc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	r2, err := Run(summaries(), sc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(r1.Rows) != len(r2.Rows) {
		t.Fatalf("row count differs: %d vs %d", len(r1.Rows), len(r2.Rows))
	}
	for i := range r1.Rows {
		if r1.Rows[i] != r2.Rows[i] {
			t.Errorf("row %d differs:\n  %+v\n  %+v", i, r1.Rows[i], r2.Rows[i])
		}
	}
}

func TestSimDeterministicSeed(t *testing.T) {
	sc := baseScenario()
	r1, _ := Run(summaries(), sc)
	sc.Seed = 999
	r2, _ := Run(summaries(), sc)
	// base (deterministic) bev share must be identical regardless of seed
	for i := range r1.Rows {
		if r1.Rows[i].BevShare != r2.Rows[i].BevShare {
			t.Errorf("deterministic bev share differs at row %d: %f vs %f", i, r1.Rows[i].BevShare, r2.Rows[i].BevShare)
		}
	}
	// but uncertainty bands should differ with a different seed (probabilistically)
	differs := false
	for i := range r1.Rows {
		if math.Abs(r1.Rows[i].BevHigh-r2.Rows[i].BevHigh) > 1e-9 {
			differs = true
		}
	}
	if !differs {
		t.Errorf("expected uncertainty bands to differ across seeds")
	}
}

func TestSimBoundsAndMonotonicity(t *testing.T) {
	r, _ := Run(summaries(), baseScenario())
	if len(r.Rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(r.Rows))
	}
	for _, row := range r.Rows {
		if row.EvShare < 0 || row.EvShare > 1 {
			t.Errorf("ev share out of [0,1]: %f", row.EvShare)
		}
		if row.BevShare < 0 || row.BevShare > row.EvShare+1e-9 {
			t.Errorf("bev share %f not within ev share %f", row.BevShare, row.EvShare)
		}
		if row.BevLow > row.BevHigh+1e-9 {
			t.Errorf("low %f > high %f", row.BevLow, row.BevHigh)
		}
	}
	// EV share should be non-decreasing toward target
	if r.Rows[len(r.Rows)-1].EvShare < r.Rows[0].EvShare {
		t.Errorf("ev share should trend upward toward target")
	}
}

func TestSimZeroBaseSkips(t *testing.T) {
	ss := []stats.Summary{{Country: "Empty", BaseYear: 2020, BaseTotalReg: 0, BaseEmp: 0}}
	r, _ := Run(ss, baseScenario())
	if len(r.Rows) != 0 {
		t.Fatalf("zero base should produce no rows, got %d", len(r.Rows))
	}
}

func TestSimDefaultScenario(t *testing.T) {
	// empty scenario should fall back to defaults without panicking
	r, err := Run(summaries(), Scenario{StartYear: 2021, EndYear: 2023})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(r.Rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(r.Rows))
	}
}
