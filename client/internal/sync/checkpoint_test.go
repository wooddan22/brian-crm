package sync

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCheckpointStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoints.json")
	store := CheckpointStore{Path: path}
	now := time.Now().UTC()

	want := []Checkpoint{{
		SourceSystem:    "apple_mail",
		SourceAccount:   "rep@example.com",
		SourceMailbox:   "INBOX",
		SourceMessageID: "message-1",
		SyncedAt:        now,
	}}

	if err := store.Save(want); err != nil {
		t.Fatalf("save checkpoint: %v", err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("load checkpoint: %v", err)
	}

	if len(got) != 1 || got[0].SourceMessageID != want[0].SourceMessageID {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
