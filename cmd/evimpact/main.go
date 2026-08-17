// Command evimpact is a locally-running scientific computing tool that evaluates
// the effect of vehicle electrification on capacity, employment and investment
// for automakers and parts suppliers. It ingests structured country-level data,
// cleans it, computes electrification statistics, runs scenario simulation and
// emits comparison tables and trend charts. Computation is reproducible and
// resumable via on-disk checkpoints.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"evimpact/internal/clean"
	"evimpact/internal/dataparse"
	"evimpact/internal/report"
	"evimpact/internal/sim"
	"evimpact/internal/state"
	"evimpact/internal/stats"
)

// Config is the JSON configuration consumed by the tool.
type Config struct {
	InputFile string         `json:"input_file"`
	OutputDir string         `json:"output_dir"`
	StateDir  string         `json:"state_dir"`
	Scenario  sim.Scenario   `json:"scenario"`
	Cleaning  clean.Config   `json:"cleaning"`
	Params    map[string]any `json:"params,omitempty"`
}

func main() {
	cfgPath := flag.String("config", "config.json", "path to JSON configuration file")
	resume := flag.Bool("resume", false, "resume from saved checkpoints if present")
	flag.Parse()

	if err := run(*cfgPath, *resume); err != nil {
		fmt.Fprintf(os.Stderr, "evimpact: %v\n", err)
		os.Exit(1)
	}
}

func run(cfgPath string, resume bool) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return fmt.Errorf("output dir: %w", err)
	}

	inputBytes, err := os.ReadFile(cfg.InputFile)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	digest := state.Digest(inputBytes, mustMarshal(cfg.Scenario), mustMarshal(cfg.Cleaning))

	mgr, err := state.New(cfg.StateDir)
	if err != nil {
		return err
	}
	if !resume {
		_ = mgr.Reset()
	}

	// Stage 1: parse
	var ds *dataparse.Dataset
	if done, _ := mgr.IsComplete(state.StageParsed, digest); done && resume {
		if err := mgr.Load(state.StageParsed, &ds); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "resumed: parsed")
	} else {
		ds, _, err = parseInput(inputBytes, cfg)
		if err != nil {
			return err
		}
		if err := mgr.Save(state.StageParsed, ds, digest, cfg.Params); err != nil {
			return err
		}
	}

	// Stage 2: clean
	var cr *clean.Result
	if done, _ := mgr.IsComplete(state.StageCleaned, digest); done && resume {
		if err := mgr.Load(state.StageCleaned, &cr); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "resumed: cleaned")
	} else {
		cr = clean.New(cfg.Cleaning).Clean(ds)
		if err := mgr.Save(state.StageCleaned, cr, digest, cfg.Params); err != nil {
			return err
		}
	}
	if len(cr.Rejections) > 0 {
		writeRejections(cfg.OutputDir, cr.Rejections)
	}

	// Stage 3: stats
	var st *stats.Result
	if done, _ := mgr.IsComplete(state.StageComputed, digest); done && resume {
		if err := mgr.Load(state.StageComputed, &st); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "resumed: computed")
	} else {
		st, err = stats.Compute(cr.Dataset)
		if err != nil {
			return err
		}
		if err := mgr.Save(state.StageComputed, st, digest, cfg.Params); err != nil {
			return err
		}
	}

	// Stage 4: simulate
	var sr *sim.Result
	if done, _ := mgr.IsComplete(state.StageSimulated, digest); done && resume {
		if err := mgr.Load(state.StageSimulated, &sr); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "resumed: simulated")
	} else {
		sr, err = sim.Run(st.Summaries, cfg.Scenario)
		if err != nil {
			return err
		}
		if err := mgr.Save(state.StageSimulated, sr, digest, cfg.Params); err != nil {
			return err
		}
	}

	// Stage 5: report (always regenerated; cheap and side-effectful)
	tables := report.BuildTables(sr, st)
	if err := writeReports(cfg.OutputDir, tables, sr); err != nil {
		return err
	}
	if err := mgr.Save(state.StageReported, map[string]string{"output_dir": cfg.OutputDir}, digest, cfg.Params); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "evimpact: %d countries, %d projected rows -> %s\n",
		len(st.Summaries), len(sr.Rows), cfg.OutputDir)
	return nil
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.InputFile == "" {
		return nil, errors.New("config: input_file is required")
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = "output"
	}
	if cfg.StateDir == "" {
		cfg.StateDir = filepath.Join(cfg.OutputDir, "state")
	}
	if cfg.Cleaning.Bounds == nil {
		cfg.Cleaning = clean.DefaultConfig()
	}
	return &cfg, nil
}

func parseInput(data []byte, cfg *Config) (*dataparse.Dataset, []dataparse.ParseError, error) {
	ds, perrs, err := dataparse.Parse(bytes.NewReader(data), dataparse.ParseConfig{})
	if err != nil {
		return nil, nil, err
	}
	if len(perrs) > 0 {
		perrPath := filepath.Join(cfg.OutputDir, "parse_errors.json")
		if e := writeJSON(perrPath, perrs); e != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", e)
		}
	}
	return ds, perrs, nil
}

func writeRejections(dir string, rejs []clean.Rejection) {
	path := filepath.Join(dir, "rejections.json")
	if err := writeJSON(path, rejs); err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
}

func writeReports(dir string, tables *report.Tables, sr *sim.Result) error {
	txtPath := filepath.Join(dir, "report.txt")
	f, err := os.Create(txtPath)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, t := range []report.Table{tables.Registration, tables.Production, tables.Employment} {
		if err := report.RenderTable(f, t); err != nil {
			return err
		}
		fmt.Fprintln(f)
	}
	if err := report.TrendChart(f, sr); err != nil {
		return err
	}

	csvPath := filepath.Join(dir, "report.csv")
	cf, err := os.Create(csvPath)
	if err != nil {
		return err
	}
	defer cf.Close()
	return report.WriteCSV(cf, tables)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func mustMarshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
