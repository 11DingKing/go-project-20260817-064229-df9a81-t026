package dataparse

import (
	"strings"
	"testing"
)

const validCSV = `country,year,total_reg,bev_reg,phev_reg,domestic_prod,energy_price,employment
China,2020,20100000,1110000,300000,25000000,0.55,4400000
Germany,2020,2920000,194000,226000,3710000,0.31,780000
`

func TestParseValid(t *testing.T) {
	ds, perrs, err := Parse(strings.NewReader(validCSV), ParseConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(perrs) != 0 {
		t.Fatalf("expected no parse errors, got %d: %v", len(perrs), perrs)
	}
	if got := len(ds.Records); got != 2 {
		t.Fatalf("expected 2 records, got %d", got)
	}
	cn := ds.Records[0]
	if cn.Country != "China" || cn.Year != 2020 {
		t.Errorf("first record = %+v", cn)
	}
	if cn.TotalReg != 20100000 || cn.BevReg != 1110000 || cn.EnergyPrice != 0.55 {
		t.Errorf("numeric fields wrong: %+v", cn)
	}
	for _, f := range []string{"total_reg", "bev_reg", "phev_reg", "domestic_prod", "energy_price", "employment"} {
		if !cn.Present[f] {
			t.Errorf("field %s should be present", f)
		}
	}
}

func TestParseUnitSuffix(t *testing.T) {
	csv := `country,year,total_reg_k,energy_price,employment
X,2020,20100,0.55,4400
`
	ds, perrs, err := Parse(strings.NewReader(csv), ParseConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(perrs) != 0 {
		t.Fatalf("expected no parse errors, got %v", perrs)
	}
	r := ds.Records[0]
	if r.TotalReg != 20100000 {
		t.Errorf("unit suffix _k not applied: got %f want 20100000", r.TotalReg)
	}
}

func TestParseErrors(t *testing.T) {
	csv := `country,year,total_reg,bev_reg,phev_reg,domestic_prod,energy_price,employment
Good,2020,1000,100,50,2000,0.5,500
,2021,1000,100,50,2000,0.5,500
BadYear,notayear,1000,100,50,2000,0.5,500
BadNum,2021,notnum,100,50,2000,0.5,500
Missing,2021,,,,,,
`
	ds, perrs, err := Parse(strings.NewReader(csv), ParseConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// rows 3 (empty country) and 4 (bad year) yield nil records; rows 5,6 parse.
	if got := len(ds.Records); got != 3 {
		t.Fatalf("expected 3 valid records, got %d", got)
	}
	if len(perrs) < 3 {
		t.Fatalf("expected at least 3 parse errors, got %d", len(perrs))
	}
	// missing-value row keeps numeric fields absent
	last := ds.Records[len(ds.Records)-1]
	if last.Present["total_reg"] {
		t.Errorf("empty cells should not be marked present")
	}
}

func TestParseMissingRequiredColumn(t *testing.T) {
	csv := `total_reg,bev_reg
1000,100
`
	_, perrs, err := Parse(strings.NewReader(csv), ParseConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, e := range perrs {
		if e.Column == "country" || e.Column == "year" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected missing-required-column errors, got %v", perrs)
	}
}
