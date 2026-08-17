package report

import (
	"bytes"
	"strings"
	"testing"

	"evimpact/internal/sim"
	"evimpact/internal/stats"
)

func sampleResult() *sim.Result {
	return &sim.Result{
		Scenario: sim.Scenario{StartYear: 2021, EndYear: 2022},
		Rows: []sim.Row{
			{Country: "A", Year: 2021, TotalReg: 1000, BevShare: 0.1, PhevShare: 0.05, EvShare: 0.15, EvProd: 100, TotalProd: 1000, Emp: 500, EmpChgPct: -0.02},
			{Country: "A", Year: 2022, TotalReg: 1100, BevShare: 0.2, PhevShare: 0.05, EvShare: 0.25, EvProd: 200, TotalProd: 1100, Emp: 510, EmpChgPct: 0.01},
			{Country: "B", Year: 2021, TotalReg: 500, BevShare: 0.3, PhevShare: 0.1, EvShare: 0.4, EvProd: 80, TotalProd: 500, Emp: 300, EmpChgPct: 0.05},
		},
	}
}

func TestBuildTables(t *testing.T) {
	st := &stats.Result{}
	tables := BuildTables(sampleResult(), st)
	if got := len(tables.Registration.Rows); got != 3 {
		t.Errorf("registration rows = %d, want 3", got)
	}
	if got := len(tables.Production.Rows); got != 3 {
		t.Errorf("production rows = %d, want 3", got)
	}
	if got := len(tables.Employment.Rows); got != 3 {
		t.Errorf("employment rows = %d, want 3", got)
	}
	// rows should be sorted by country then year
	if tables.Registration.Rows[0][0] != "A" || tables.Registration.Rows[1][0] != "A" {
		t.Errorf("expected A rows first, got %v", tables.Registration.Rows[0])
	}
}

func TestRenderTable(t *testing.T) {
	st := &stats.Result{}
	tables := BuildTables(sampleResult(), st)
	var buf bytes.Buffer
	if err := RenderTable(&buf, tables.Registration); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "Registration Share by Country") {
		t.Errorf("missing title in output:\n%s", out)
	}
	if !strings.Contains(out, "BEV%") {
		t.Errorf("missing header in output:\n%s", out)
	}
	if !strings.Contains(out, "A") {
		t.Errorf("missing data row in output:\n%s", out)
	}
}

func TestTrendChart(t *testing.T) {
	var buf bytes.Buffer
	if err := TrendChart(&buf, sampleResult()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "EV Penetration Trend") {
		t.Errorf("missing trend title:\n%s", out)
	}
	if !strings.Contains(out, "█") {
		t.Errorf("expected ASCII bars in trend chart:\n%s", out)
	}
}

func TestWriteCSV(t *testing.T) {
	st := &stats.Result{}
	tables := BuildTables(sampleResult(), st)
	var buf bytes.Buffer
	if err := WriteCSV(&buf, tables); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "Country,Year,TotalReg") {
		t.Errorf("missing CSV header:\n%s", out)
	}
}
