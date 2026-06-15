package appstate

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSQLiteStorePersistsPreferenceStatusAndBookkeeping(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	if err := store.SaveBackgroundPreference(ctx, BackgroundPreferenceEnabled); err != nil {
		t.Fatalf("SaveBackgroundPreference() error = %v", err)
	}
	if err := store.AppendStatus(ctx, StatusRecord{
		ID:              "status-1",
		Kind:            StatusKindCheckFinished,
		ConnectionState: ConnectionStateConnected,
		CheckResult:     CheckResultSuccess,
		Message:         "connected",
		OccurredAt:      now,
	}); err != nil {
		t.Fatalf("AppendStatus(success) error = %v", err)
	}
	if err := store.AppendStatus(ctx, StatusRecord{
		ID:              "status-2",
		Kind:            StatusKindRecoverableError,
		ConnectionState: ConnectionStateRecoverableFailure,
		CheckResult:     CheckResultError,
		Error:           "config read failed",
		OccurredAt:      now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("AppendStatus(error) error = %v", err)
	}
	if err := store.SaveSyncBookkeeping(ctx, SyncBookkeeping{
		SourceSystem:  "mail",
		SourceAccount: "user@example.test",
		Watermark:     "opaque-watermark",
		UpdatedAt:     now.Add(2 * time.Minute),
	}); err != nil {
		t.Fatalf("SaveSyncBookkeeping() error = %v", err)
	}

	history, err := store.ListStatusHistory(ctx, 10)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("status history length = %d, want 2", len(history))
	}
	if history[0].ID != "status-2" || history[1].ID != "status-1" {
		t.Fatalf("history order = %q, %q; want newest first", history[0].ID, history[1].ID)
	}

	snapshot, err := store.LoadSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}
	if snapshot.BackgroundPreference != BackgroundPreferenceEnabled {
		t.Fatalf("BackgroundPreference = %q, want %q", snapshot.BackgroundPreference, BackgroundPreferenceEnabled)
	}
	if snapshot.LatestStatus == nil || snapshot.LatestStatus.ID != "status-2" {
		t.Fatalf("LatestStatus = %#v, want status-2", snapshot.LatestStatus)
	}
	if snapshot.LastSuccessfulCheck == nil || !snapshot.LastSuccessfulCheck.Equal(now) {
		t.Fatalf("LastSuccessfulCheck = %v, want %v", snapshot.LastSuccessfulCheck, now)
	}
}

func TestSQLiteStoreDefaultsAndHistoryLimit(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))

	snapshot, err := store.LoadSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}
	if snapshot.BackgroundPreference != BackgroundPreferencePaused {
		t.Fatalf("BackgroundPreference = %q, want %q", snapshot.BackgroundPreference, BackgroundPreferencePaused)
	}
	if snapshot.LatestStatus != nil {
		t.Fatalf("LatestStatus = %#v, want nil", snapshot.LatestStatus)
	}

	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for i, id := range []string{"one", "two", "three"} {
		if err := store.AppendStatus(ctx, StatusRecord{ID: id, Kind: StatusKindCheckStarted, OccurredAt: base.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatalf("AppendStatus(%q) error = %v", id, err)
		}
	}
	history, err := store.ListStatusHistory(ctx, 2)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	if len(history) != 2 || history[0].ID != "three" || history[1].ID != "two" {
		t.Fatalf("limited history = %#v, want three then two", history)
	}
}

func TestSQLiteStorePersistsOnlySanitizedStatusStrings(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(filepath.Join(t.TempDir(), "app-state.sqlite"))

	err := store.AppendStatus(ctx, StatusRecord{
		ID:         "sanitized",
		Kind:       StatusKindRecoverableError,
		Message:    "token [REDACTED] submitted",
		Error:      "pairing code [REDACTED] failed",
		OccurredAt: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("AppendStatus() error = %v", err)
	}

	history, err := store.ListStatusHistory(ctx, 1)
	if err != nil {
		t.Fatalf("ListStatusHistory() error = %v", err)
	}
	joined := history[0].Message + history[0].Error
	for _, secret := range []string{"raw-device-token", "PAIR-123", "Bearer"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("status history contains secret marker %q: %#v", secret, history[0])
		}
	}
}
