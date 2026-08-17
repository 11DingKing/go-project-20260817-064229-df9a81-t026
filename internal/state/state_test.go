package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateSaveLoad(t *testing.T) {
	dir := t.TempDir()
	mgr, err := New(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	digest := Digest([]byte("input-a"))
	payload := map[string]any{"records": 42, "note": "checkpoint"}
	if err := mgr.Save(StageParsed, payload, digest, nil); err != nil {
		t.Fatalf("save: %v", err)
	}

	done, err := mgr.IsComplete(StageParsed, digest)
	if err != nil {
		t.Fatalf("isComplete: %v", err)
	}
	if !done {
		t.Fatalf("expected StageParsed complete")
	}

	var loaded map[string]any
	if err := mgr.Load(StageParsed, &loaded); err != nil {
		t.Fatalf("load: %v", err)
	}
	if int(loaded["records"].(float64)) != 42 {
		t.Errorf("loaded records = %v, want 42", loaded["records"])
	}
	// manifest file exists on disk
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Errorf("manifest not written: %v", err)
	}
}

func TestStateResumeDigest(t *testing.T) {
	dir := t.TempDir()
	mgr, _ := New(dir)
	d1 := Digest([]byte("input-a"))
	d2 := Digest([]byte("input-b"))
	_ = mgr.Save(StageParsed, map[string]int{"x": 1}, d1, nil)

	done, _ := mgr.IsComplete(StageParsed, d1)
	if !done {
		t.Fatalf("stage should be complete for matching digest")
	}
	done, _ = mgr.IsComplete(StageParsed, d2)
	if done {
		t.Fatalf("stage should NOT be complete for different digest")
	}
}

func TestStateReset(t *testing.T) {
	dir := t.TempDir()
	mgr, _ := New(dir)
	d := Digest([]byte("x"))
	_ = mgr.Save(StageParsed, map[string]int{"x": 1}, d, nil)
	if err := mgr.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	done, _ := mgr.IsComplete(StageParsed, d)
	if done {
		t.Fatalf("expected no complete stages after reset")
	}
}

func TestStateStagesAfter(t *testing.T) {
	after := StagesAfter(StageComputed)
	if len(after) != 2 {
		t.Fatalf("expected 2 stages after computed, got %d: %v", len(after), after)
	}
	if after[0] != StageSimulated || after[1] != StageReported {
		t.Errorf("unexpected order: %v", after)
	}
}

func TestStateResumeContinuity(t *testing.T) {
	dir := t.TempDir()
	mgr, _ := New(dir)
	d := Digest([]byte("resume-input"))
	// simulate finishing parsed + cleaned stages
	_ = mgr.Save(StageParsed, map[string]int{"p": 1}, d, nil)
	_ = mgr.Save(StageCleaned, map[string]int{"c": 1}, d, nil)

	completed, err := mgr.CompletedStages(d)
	if err != nil {
		t.Fatalf("completed stages: %v", err)
	}
	if len(completed) != 2 {
		t.Fatalf("expected 2 completed stages, got %d", len(completed))
	}
	// stale digest resets state
	other := Digest([]byte("other"))
	otherDone, err := mgr.CompletedStages(other)
	if err != nil {
		t.Fatalf("other digest: %v", err)
	}
	if len(otherDone) != 0 {
		t.Fatalf("expected 0 completed for stale digest, got %v", otherDone)
	}
}
