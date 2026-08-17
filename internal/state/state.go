// Package state manages persistent checkpoints so a long simulation can resume
// after interruption without recomputing finished stages. Checkpoints are JSON
// files written atomically into a state directory; a manifest records which
// stages are complete and the input digest they belong to.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Stage enumerates the pipeline phases that can be checkpointed.
type Stage string

const (
	StageParsed    Stage = "parsed"
	StageCleaned   Stage = "cleaned"
	StageComputed  Stage = "computed"
	StageSimulated Stage = "simulated"
	StageReported  Stage = "reported"
)

// orderedStages defines execution order for resume decisions.
var orderedStages = []Stage{StageParsed, StageCleaned, StageComputed, StageSimulated, StageReported}

// Manifest tracks completed stages and the input digest they were built from.
type Manifest struct {
	Digest    string         `json:"digest"`
	Completed []Stage        `json:"completed"`
	UpdatedAt time.Time      `json:"updated_at"`
	Params    map[string]any `json:"params,omitempty"`
}

// Manager reads and writes checkpoints in a directory.
type Manager struct {
	dir string
}

// New creates a Manager backed by dir, creating it if needed.
func New(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("state dir: %w", err)
	}
	return &Manager{dir: dir}, nil
}

// Digest returns a hex SHA-256 of the concatenation of inputs, used to detect
// changed inputs and invalidate stale checkpoints.
func Digest(inputs ...[]byte) string {
	h := sha256.New()
	for _, in := range inputs {
		h.Write(in)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Save writes a checkpoint for a stage and marks it complete in the manifest.
// The write is atomic: a temp file is renamed into place, so an interrupted
// write never leaves a half-written checkpoint.
func (m *Manager) Save(stage Stage, payload any, digest string, params map[string]any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", stage, err)
	}
	final := filepath.Join(m.dir, fmt.Sprintf("checkpoint_%s.json", stage))
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", stage, err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("rename %s: %w", stage, err)
	}
	return m.markComplete(stage, digest, params)
}

// Load reads a checkpoint for a stage into the given pointer.
func (m *Manager) Load(stage Stage, out any) error {
	path := filepath.Join(m.dir, fmt.Sprintf("checkpoint_%s.json", stage))
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("load %s: %w", stage, err)
	}
	return json.Unmarshal(data, out)
}

// CompletedStages returns the set of completed stages for the given digest.
// Stages belonging to a different (stale) digest are ignored and the manifest
// is reset.
func (m *Manager) CompletedStages(digest string) ([]Stage, error) {
	man, err := m.readManifest()
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if man.Digest != digest {
		// inputs changed: discard stale state
		_ = m.Reset()
		return nil, nil
	}
	return man.Completed, nil
}

// IsComplete reports whether a stage is in the completed set for the digest.
func (m *Manager) IsComplete(stage Stage, digest string) (bool, error) {
	done, err := m.CompletedStages(digest)
	if err != nil {
		return false, err
	}
	for _, s := range done {
		if s == stage {
			return true, nil
		}
	}
	return false, nil
}

// Reset removes all checkpoints and the manifest.
func (m *Manager) Reset() error {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(m.dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) markComplete(stage Stage, digest string, params map[string]any) error {
	man, _ := m.readManifest()
	if man == nil {
		man = &Manifest{}
	}
	if man.Digest == "" {
		man.Digest = digest
	}
	man.Digest = digest
	man.UpdatedAt = time.Now().UTC()
	man.Params = params
	seen := map[Stage]bool{}
	var ordered []Stage
	for _, s := range orderedStages {
		if man.hasStage(s) || s == stage {
			if !seen[s] {
				ordered = append(ordered, s)
				seen[s] = true
			}
		}
	}
	// preserve any extras not in orderedStages
	for _, s := range man.Completed {
		if !seen[s] {
			ordered = append(ordered, s)
			seen[s] = true
		}
	}
	man.Completed = ordered
	return m.writeManifest(man)
}

func (m *Manager) readManifest() (*Manifest, error) {
	path := filepath.Join(m.dir, "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var man Manifest
	if err := json.Unmarshal(data, &man); err != nil {
		return nil, err
	}
	return &man, nil
}

func (m *Manager) writeManifest(man *Manifest) error {
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err
	}
	final := filepath.Join(m.dir, "manifest.json")
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

func (man *Manifest) hasStage(s Stage) bool {
	for _, c := range man.Completed {
		if c == s {
			return true
		}
	}
	return false
}

// StagesAfter returns stages that come strictly after the given stage in
// execution order.
func StagesAfter(stage Stage) []Stage {
	out := []Stage{}
	seen := false
	for _, s := range orderedStages {
		if seen {
			out = append(out, s)
		}
		if s == stage {
			seen = true
		}
	}
	return out
}
