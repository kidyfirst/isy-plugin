// Package storage manages local-only ~/.isy state, credentials, and pending skill events.
package storage

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// PendingEvent is a single privacy-safe skill hit appended to ~/.isy/pending.jsonl.
// Raw prompts, model responses, code, and absolute paths are never stored.
type PendingEvent struct {
	TS       time.Time `json:"ts"`
	Date     string    `json:"date"`
	Source   string    `json:"source"`
	Origin   string    `json:"origin"`
	Keyword  string    `json:"keyword"`
	Category string    `json:"category"`
	Count    int       `json:"count"`
	Weight   float64   `json:"weight"`
}

// Credentials stores the device identity and bearer token with 0600 permissions.
type Credentials struct {
	ServerURL   string `json:"server_url"`
	UserID      string `json:"user_id"`
	DeviceID    string `json:"device_id"`
	AccessToken string `json:"access_token"`
	IsGuest     bool   `json:"is_guest"`
}

// SyncState tracks idle-sync throttling.
type SyncState struct {
	LastSyncAt   time.Time `json:"last_sync_at"`
	PendingCount int       `json:"pending_count"`
}

// Store encapsulates filesystem operations under baseDir (defaults to ~/.isy).
type Store struct {
	baseDir string
}

// DefaultDir returns ISY_HOME when set, otherwise ~/.isy.
func DefaultDir() (string, error) {
	if custom := os.Getenv("ISY_HOME"); custom != "" {
		return custom, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".isy"), nil
}

// NewStore creates a Store rooted at baseDir, creating the directory with 0700 perms.
func NewStore(baseDir string) (*Store, error) {
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return nil, err
	}
	return &Store{baseDir: baseDir}, nil
}

func (s *Store) pendingPath() string { return filepath.Join(s.baseDir, "pending.jsonl") }
func (s *Store) statePath() string   { return filepath.Join(s.baseDir, "state.json") }
func (s *Store) credsPath() string   { return filepath.Join(s.baseDir, "credentials.json") }

// AppendEvents appends sanitized skill hits to pending.jsonl and updates PendingCount.
func (s *Store) AppendEvents(events []PendingEvent) error {
	if len(events) == 0 {
		return nil
	}
	f, err := os.OpenFile(s.pendingPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	for _, ev := range events {
		if err := enc.Encode(ev); err != nil {
			return err
		}
	}

	st, _ := s.LoadState()
	st.PendingCount += len(events)
	return s.SaveState(st)
}

// ReadPending loads all unsynced events from pending.jsonl.
func (s *Store) ReadPending() ([]PendingEvent, error) {
	f, err := os.Open(s.pendingPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []PendingEvent{}, nil
		}
		return nil, err
	}
	defer f.Close()

	events := make([]PendingEvent, 0)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev PendingEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		events = append(events, ev)
	}
	return events, scanner.Err()
}

// ClearPending truncates pending.jsonl after a successful sync and updates LastSyncAt.
func (s *Store) ClearPending(syncedAt time.Time) error {
	if err := os.WriteFile(s.pendingPath(), nil, 0o600); err != nil {
		return err
	}
	return s.SaveState(SyncState{
		LastSyncAt:   syncedAt.UTC(),
		PendingCount: 0,
	})
}

// LoadState reads sync throttle state.
func (s *Store) LoadState() (SyncState, error) {
	data, err := os.ReadFile(s.statePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SyncState{}, nil
		}
		return SyncState{}, err
	}
	var st SyncState
	if err := json.Unmarshal(data, &st); err != nil {
		return SyncState{}, err
	}
	return st, nil
}

// SaveState persists sync throttle state.
func (s *Store) SaveState(st SyncState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.statePath(), data, 0o600)
}

// ShouldFlush returns true when there are pending events and minInterval has elapsed.
func (s *Store) ShouldFlush(now time.Time, minInterval time.Duration) (bool, error) {
	st, err := s.LoadState()
	if err != nil {
		return false, err
	}
	if st.PendingCount == 0 {
		return false, nil
	}
	if st.LastSyncAt.IsZero() {
		return true, nil
	}
	return now.Sub(st.LastSyncAt) >= minInterval, nil
}

// SaveCredentials writes credentials.json with strict 0600 permissions.
func (s *Store) SaveCredentials(c Credentials) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.credsPath(), data, 0o600)
}

// LoadCredentials reads credentials.json if present.
func (s *Store) LoadCredentials() (*Credentials, error) {
	data, err := os.ReadFile(s.credsPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var c Credentials
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}
	return &c, nil
}
