package sync

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const stateVersion = "1.0.0"
const stateFileName = "sync-state.json"
const stateDirName = ".notion2md"

// SyncState holds the persistent state for incremental sync.
type SyncState struct {
	Version          string            `json:"version"`
	LastSyncTime     time.Time         `json:"last_sync_time"`
	LastFullSyncTime time.Time         `json:"last_full_sync_time"`
	TotalSyncs       int               `json:"total_syncs"`
	PageEditTimes    map[string]time.Time `json:"page_edit_times"`
}

// StateService manages sync state persistence to a JSON file.
type StateService struct {
	outputDir string
	state     *SyncState
}

// NewStateService creates a new StateService for the given output directory.
func NewStateService(outputDir string) *StateService {
	return &StateService{
		outputDir: outputDir,
	}
}

// StateDir returns the directory where state files are stored.
func (s *StateService) StateDir() string {
	return filepath.Join(s.outputDir, stateDirName)
}

func (s *StateService) stateFilePath() string {
	return filepath.Join(s.StateDir(), stateFileName)
}

// Load reads the sync state from disk. Creates an empty state if none exists.
func (s *StateService) Load() error {
	path := s.stateFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.state = &SyncState{
				Version:       stateVersion,
				PageEditTimes: make(map[string]time.Time),
			}
			return nil
		}
		return fmt.Errorf("read sync state: %w", err)
	}

	var state SyncState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("parse sync state: %w", err)
	}

	if state.PageEditTimes == nil {
		state.PageEditTimes = make(map[string]time.Time)
	}

	s.state = &state
	return nil
}

// Save writes the sync state to disk.
func (s *StateService) Save() error {
	if s.state == nil {
		return fmt.Errorf("sync state not initialized")
	}

	if err := os.MkdirAll(s.StateDir(), 0755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}

	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal sync state: %w", err)
	}

	if err := os.WriteFile(s.stateFilePath(), data, 0644); err != nil {
		return fmt.Errorf("write sync state: %w", err)
	}

	return nil
}

// GetState returns the current sync state.
func (s *StateService) GetState() *SyncState {
	return s.state
}

// NeedsSync returns true if a page needs to be synced (new or modified).
func (s *StateService) NeedsSync(pageID string, lastEditedTime time.Time) bool {
	if s.state == nil {
		return true
	}
	prevTime, existed := s.state.PageEditTimes[pageID]
	if !existed {
		return true
	}
	return lastEditedTime.After(prevTime)
}

// UpdatePage records the sync state for a page.
func (s *StateService) UpdatePage(pageID string, lastEditedTime time.Time) {
	if s.state == nil {
		return
	}
	s.state.PageEditTimes[pageID] = lastEditedTime
}

// GetDeletedPageIDs returns page IDs that existed in the previous state
// but are no longer present in the current set.
func (s *StateService) GetDeletedPageIDs(currentIDs []string) []string {
	if s.state == nil {
		return nil
	}
	currentSet := make(map[string]bool, len(currentIDs))
	for _, id := range currentIDs {
		currentSet[id] = true
	}
	var deleted []string
	for id := range s.state.PageEditTimes {
		if !currentSet[id] {
			deleted = append(deleted, id)
		}
	}
	return deleted
}

// MarkComplete updates the sync metadata and saves to disk.
func (s *StateService) MarkComplete(isFullSync bool) error {
	if s.state == nil {
		return fmt.Errorf("sync state not initialized")
	}

	now := time.Now()
	s.state.LastSyncTime = now
	s.state.TotalSyncs++

	if isFullSync {
		s.state.LastFullSyncTime = now
	}

	return s.Save()
}

// Reset clears all sync state.
func (s *StateService) Reset() error {
	s.state = &SyncState{
		Version:       stateVersion,
		PageEditTimes: make(map[string]time.Time),
	}
	return s.Save()
}

// GetStats returns summary statistics about the sync state.
func (s *StateService) GetStats() (totalPages int, lastSyncTime time.Time, lastFullSyncTime time.Time, totalSyncs int) {
	if s.state == nil {
		return 0, time.Time{}, time.Time{}, 0
	}
	return len(s.state.PageEditTimes), s.state.LastSyncTime, s.state.LastFullSyncTime, s.state.TotalSyncs
}
