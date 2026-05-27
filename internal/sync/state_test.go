package sync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStateServiceLoadNew(t *testing.T) {
	tmpDir := t.TempDir()
	svc := NewStateService(tmpDir)

	if err := svc.Load(); err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	state := svc.GetState()
	if state == nil {
		t.Fatal("state should not be nil after Load()")
	}
	if state.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", state.Version, "1.0.0")
	}
	if len(state.PageEditTimes) != 0 {
		t.Errorf("PageEditTimes should be empty, got %d entries", len(state.PageEditTimes))
	}
}

func TestStateServiceSaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	svc := NewStateService(tmpDir)

	if err := svc.Load(); err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	svc.UpdatePage("page-1", time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC))
	svc.UpdatePage("page-2", time.Date(2026, 1, 16, 10, 0, 0, 0, time.UTC))

	if err := svc.MarkComplete(true); err != nil {
		t.Fatalf("MarkComplete() error: %v", err)
	}

	// Reload from disk
	svc2 := NewStateService(tmpDir)
	if err := svc2.Load(); err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	state := svc2.GetState()
	if len(state.PageEditTimes) != 2 {
		t.Fatalf("expected 2 pages, got %d", len(state.PageEditTimes))
	}
	if state.PageEditTimes["page-1"].Equal(time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)) == false {
		t.Errorf("page-1 edit time mismatch: %v", state.PageEditTimes["page-1"])
	}
	if state.TotalSyncs != 1 {
		t.Errorf("TotalSyncs = %d, want 1", state.TotalSyncs)
	}
	if state.LastFullSyncTime.IsZero() {
		t.Error("LastFullSyncTime should not be zero after full sync")
	}
}

func TestStateServiceNeedsSync(t *testing.T) {
	tmpDir := t.TempDir()
	svc := NewStateService(tmpDir)
	svc.Load()

	editTime := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	svc.UpdatePage("page-1", editTime)

	// New page — needs sync
	if !svc.NeedsSync("page-2", editTime) {
		t.Error("new page should need sync")
	}

	// Same edit time — no sync needed
	if svc.NeedsSync("page-1", editTime) {
		t.Error("page with same edit time should not need sync")
	}

	// Newer edit time — needs sync
	newerTime := editTime.Add(1 * time.Hour)
	if !svc.NeedsSync("page-1", newerTime) {
		t.Error("page with newer edit time should need sync")
	}
}

func TestStateServiceGetDeletedPageIDs(t *testing.T) {
	tmpDir := t.TempDir()
	svc := NewStateService(tmpDir)
	svc.Load()

	svc.UpdatePage("page-1", time.Now())
	svc.UpdatePage("page-2", time.Now())

	deleted := svc.GetDeletedPageIDs([]string{"page-1", "page-3"})
	if len(deleted) != 1 {
		t.Fatalf("expected 1 deleted page, got %d", len(deleted))
	}
	if deleted[0] != "page-2" {
		t.Errorf("deleted[0] = %q, want %q", deleted[0], "page-2")
	}
}

func TestStateServiceReset(t *testing.T) {
	tmpDir := t.TempDir()
	svc := NewStateService(tmpDir)
	svc.Load()

	svc.UpdatePage("page-1", time.Now())
	svc.MarkComplete(false)

	if err := svc.Reset(); err != nil {
		t.Fatalf("Reset() error: %v", err)
	}

	state := svc.GetState()
	if len(state.PageEditTimes) != 0 {
		t.Errorf("PageEditTimes should be empty after reset, got %d", len(state.PageEditTimes))
	}
	if state.TotalSyncs != 0 {
		t.Errorf("TotalSyncs should be 0 after reset, got %d", state.TotalSyncs)
	}
}

func TestStateFilePath(t *testing.T) {
	svc := NewStateService("/tmp/test-output")
	expected := filepath.Join("/tmp/test-output", ".notion2md", "sync-state.json")
	if svc.stateFilePath() != expected {
		t.Errorf("stateFilePath() = %q, want %q", svc.stateFilePath(), expected)
	}
}

// Ensure os import is used
var _ = os.ReadFile
