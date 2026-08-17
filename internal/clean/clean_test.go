package clean

import (
	"testing"

	"evimpact/internal/dataparse"
)

func records(rs ...dataparse.Record) *dataparse.Dataset {
	return &dataparse.Dataset{Records: rs, Unit: "count"}
}

func mk(country string, year int, present map[string]bool) dataparse.Record {
	r := dataparse.Record{Country: country, Year: year, Present: map[string]bool{}}
	for f, v := range present {
		if v {
			switch f {
			case "total_reg":
				r.TotalReg = 1000
			case "bev_reg":
				r.BevReg = 100
			case "phev_reg":
				r.PhevReg = 50
			case "domestic_prod":
				r.DomesticProd = 2000
			case "energy_price":
				r.EnergyPrice = 0.5
			case "employment":
				r.Employment = 500
			}
			r.Present[f] = true
		}
	}
	return r
}

func allPresent(country string, year int) dataparse.Record {
	return mk(country, year, map[string]bool{
		"total_reg": true, "bev_reg": true, "phev_reg": true,
		"domestic_prod": true, "energy_price": true, "employment": true,
	})
}

func TestCleanDedupMerge(t *testing.T) {
	ds := records(
		allPresent("X", 2020),
		allPresent("X", 2020),
	)
	res := New(DefaultConfig()).Clean(ds)
	if got := len(res.Dataset.Records); got != 1 {
		t.Fatalf("expected 1 deduped record, got %d", got)
	}
	if len(res.Issues) == 0 {
		t.Fatalf("expected a dedup issue, got none")
	}
	// merged value should be the average (1000 unchanged since both equal)
	if res.Dataset.Records[0].TotalReg != 1000 {
		t.Errorf("merged total_reg = %f, want 1000", res.Dataset.Records[0].TotalReg)
	}
}

func TestCleanMissingImputation(t *testing.T) {
	ds := records(
		mk("Y", 2018, map[string]bool{"total_reg": true, "employment": true, "bev_reg": true, "phev_reg": true, "domestic_prod": true, "energy_price": true}),
		mk("Y", 2020, map[string]bool{"total_reg": true, "employment": true, "bev_reg": true, "phev_reg": true, "domestic_prod": true, "energy_price": true}),
		mk("Y", 2019, map[string]bool{}), // all missing -> impute via interpolation
	)
	res := New(DefaultConfig()).Clean(ds)
	if len(res.Dataset.Records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(res.Dataset.Records))
	}
	impFound := false
	for _, iss := range res.Issues {
		if iss.Field == "total_reg" && iss.Message != "" {
			impFound = true
		}
	}
	if !impFound {
		t.Fatalf("expected imputation issues, got %v", res.Issues)
	}
}

func TestCleanRejectionMissingThreshold(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MissingThreshold = 0.4
	// row with only 1 of 6 fields present -> 83% missing -> rejected
	ds := records(
		mk("Z", 2020, map[string]bool{"total_reg": true}),
	)
	res := New(cfg).Clean(ds)
	if len(res.Rejections) != 1 {
		t.Fatalf("expected 1 rejection, got %d: %+v", len(res.Rejections), res.Rejections)
	}
	if len(res.Dataset.Records) != 0 {
		t.Fatalf("expected 0 surviving records, got %d", len(res.Dataset.Records))
	}
}

func TestCleanRejectionBelowMin(t *testing.T) {
	r := allPresent("Z", 2020)
	r.EnergyPrice = -1 // below min 0
	ds := records(r)
	res := New(DefaultConfig()).Clean(ds)
	if len(res.Rejections) != 1 {
		t.Fatalf("expected rejection for negative value, got %d", len(res.Rejections))
	}
}

func TestCleanAnomalyFlag(t *testing.T) {
	r := allPresent("Z", 2020)
	r.EnergyPrice = 6 // above max 5 but not below min -> flagged, not rejected
	ds := records(r)
	res := New(DefaultConfig()).Clean(ds)
	if len(res.Rejections) != 0 {
		t.Fatalf("expected no rejection, got %d", len(res.Rejections))
	}
	if len(res.Issues) == 0 {
		t.Fatalf("expected anomaly issue for out-of-range-high value")
	}
}
