package applemail

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
)

func TestPhase6DiagnosticsAreSanitizedAcrossAdapterSurfaces(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{{
			RowID:           1601,
			SourceAccount:   "work@example.test",
			SourceMailbox:   "inbox",
			SourceMessageID: "privacy-1601",
			OccurredAt:      time.Date(2026, 6, 20, 12, 0, 1, 0, time.UTC),
			Subject:         "Privacy",
			RawHeaders:      map[string]string{"Message-ID": "<privacy-1601@example.test>"},
		}},
		DiagnosticInputs: []string{
			"/Users/example/Library/Mail/V10/Envelope Index.sqlite",
			filepath.Join(t.TempDir(), "Library", "Mail", "V10", "Envelope Index.sqlite"),
			"Customer body secret should not appear",
			"Message-ID: <privacy-1601@example.test>",
			"Authorization: Bearer raw-token",
			"PAIR-SECRET",
		},
	})
	writePhase3MessageFileAt(t, filepath.Join(root, "Messages", "inbox", "privacy-1601.emlx"), "99\nshort")

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Diagnostics) == 0 {
		t.Fatalf("Diagnostics is empty, want sanitized aggregate diagnostics")
	}
	for _, diagnostic := range result.Diagnostics {
		assertPhase6NoDiagnosticLeak(t, diagnostic)
		if !phase6CoarseDiagnostic(diagnostic) {
			t.Fatalf("diagnostic = %q, want coarse layout/schema/count/redaction fact", diagnostic)
		}
	}
}

func TestPhase6ProbeAndScanPreserveSourceFileHashesAndModTimes(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos14-sonoma", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{{
			RowID:           1701,
			SourceAccount:   "work@example.test",
			SourceMailbox:   "inbox",
			SourceMessageID: "immutable-1701",
			OccurredAt:      time.Date(2026, 6, 20, 12, 0, 1, 0, time.UTC),
			Subject:         "Immutable",
		}},
	})
	for path, contents := range map[string]string{
		filepath.Join(root, "Envelope Index.sqlite-shm"):             "sidecar shm\n",
		filepath.Join(root, "Envelope Index.sqlite-wal"):             "sidecar wal\n",
		filepath.Join(root, "MailData", "Envelope Index.sqlite-shm"): "nested sidecar shm\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", path, err)
		}
	}

	before := phase6SnapshotFiles(t, root)
	adapter := NewAdapter(nil)
	if _, err := adapter.Probe(context.Background(), ProbeRequest{Root: root}); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	result, err := adapter.Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !result.AccessTrace.SQLiteReadOnly || !result.AccessTrace.MessageFilesReadOnly {
		t.Fatalf("AccessTrace = %#v, want read-only source access", result.AccessTrace)
	}
	if result.AccessTrace.AppleMailAutomationInvoked || result.AccessTrace.NetworkFetches != 0 || len(result.AccessTrace.WriteOperations) != 0 {
		t.Fatalf("AccessTrace = %#v, want no automation, network fetches, or writes", result.AccessTrace)
	}
	after := phase6SnapshotFiles(t, root)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("source files changed\nbefore=%#v\nafter=%#v", before, after)
	}
}

func TestPhase6ScanMetadataAggregatesMixedSuccessAndSkips(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{
			phase6Message(1801, "good-1801"),
			phase6Message(1802, "missing-1802"),
			phase6Message(1803, "corrupt-1803"),
		},
	})
	if err := os.Remove(filepath.Join(root, "Messages", "inbox", "missing-1802.emlx")); err != nil {
		t.Fatalf("Remove missing fixture message error = %v", err)
	}
	writePhase3MessageFileAt(t, filepath.Join(root, "Messages", "inbox", "corrupt-1803.emlx"), "99\nshort")

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.Metadata.Scanned != 3 || result.Metadata.Emitted != 1 || result.Metadata.Skipped != 2 {
		t.Fatalf("Metadata = %#v, want scanned=3 emitted=1 skipped=2", result.Metadata)
	}
	if len(result.Store.Messages) != 1 || result.Store.Messages[0].SourceMessageID != "good-1801" {
		t.Fatalf("Store.Messages = %#v, want only good message emitted", result.Store.Messages)
	}
	if result.CursorProposal.HighestRowID != 1803 {
		t.Fatalf("CursorProposal = %#v, want cursor past deterministic skips", result.CursorProposal)
	}
	for _, diagnostic := range result.Diagnostics {
		assertPhase6NoDiagnosticLeak(t, diagnostic)
	}
}

func phase6Message(rowID int64, sourceID string) extractionMessage {
	return extractionMessage{
		RowID:           rowID,
		SourceAccount:   "work@example.test",
		SourceMailbox:   "inbox",
		SourceMessageID: sourceID,
		OccurredAt:      time.Date(2026, 6, 20, 12, 0, int(rowID%60), 0, time.UTC),
		Subject:         "Phase 6 " + sourceID,
	}
}

type phase6FileSnapshot map[string]phase6FileState

type phase6FileState struct {
	SHA256  [32]byte
	ModTime time.Time
	Size    int64
}

func phase6SnapshotFiles(t *testing.T, root string) phase6FileSnapshot {
	t.Helper()
	snapshot := phase6FileSnapshot{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		snapshot[rel] = phase6FileState{
			SHA256:  sha256.Sum256(contents),
			ModTime: info.ModTime(),
			Size:    info.Size(),
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %q error = %v", root, err)
	}
	return snapshot
}

func assertPhase6NoDiagnosticLeak(t *testing.T, diagnostic string) {
	t.Helper()
	for _, forbidden := range []string{
		"/Users/",
		"/Library/Mail",
		"/private/",
		"Customer body secret should not appear",
		"Message-ID:",
		"Authorization:",
		"Bearer raw-token",
		"PAIR-SECRET",
		"<privacy-1601@example.test>",
	} {
		if strings.Contains(diagnostic, forbidden) {
			t.Fatalf("diagnostic %q contains forbidden %q", diagnostic, forbidden)
		}
	}
}

func phase6CoarseDiagnostic(diagnostic string) bool {
	return diagnostic == "" ||
		strings.Contains(diagnostic, "layout") ||
		strings.Contains(diagnostic, "schema") ||
		strings.Contains(diagnostic, "count") ||
		strings.HasPrefix(diagnostic, "[redacted-")
}
