package storage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atreus-go/tools/isy/internal/storage"
)

func TestStorePendingBufferAndThrottle(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	now := time.Now().UTC()
	if err := s.AppendEvents([]storage.PendingEvent{
		{TS: now, Date: "2026-12-29", Source: "antigravity", Origin: "tool_action", Keyword: "go", Category: "lang", Count: 2, Weight: 1.2},
		{TS: now, Date: "2026-12-29", Source: "claude", Origin: "user_prompt", Keyword: "kratos", Category: "framework", Count: 1, Weight: 1.4},
	}); err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}

	should, err := s.ShouldFlush(now, 15*time.Minute)
	if err != nil || !should {
		t.Fatalf("expected ShouldFlush=true on first pending batch, got %v err=%v", should, err)
	}

	events, err := s.ReadPending()
	if err != nil || len(events) != 2 {
		t.Fatalf("expected 2 pending events, got %d err=%v", len(events), err)
	}

	if err := s.ClearPending(now); err != nil {
		t.Fatalf("ClearPending: %v", err)
	}

	should, err = s.ShouldFlush(now.Add(5*time.Minute), 15*time.Minute)
	if err != nil || should {
		t.Fatalf("expected ShouldFlush=false after clear, got %v err=%v", should, err)
	}
}

func TestStoreCredentialsUses0600Permissions(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.SaveCredentials(storage.Credentials{
		ServerURL:   "http://127.0.0.1:8000",
		UserID:      "usr_1",
		DeviceID:    "dev_12345678",
		AccessToken: "sr_dev_secret",
		IsGuest:     true,
	}); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "credentials.json"))
	if err != nil {
		t.Fatalf("stat credentials.json: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", perm)
	}
}
