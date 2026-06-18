package sync

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

func TestRunDryRunUsesAppleMailReaderBoundary(t *testing.T) {
	reader := &recordingAppleMailReader{store: runAppleMailStoreFixture("macos14-sonoma", "inbox", "m101")}

	if err := RunWithContext(context.Background(), Config{
		APIBaseURL:     "http://cloud.example.test",
		DryRun:         true,
		AppleMailStore: reader.store,
		Reader:         reader,
	}); err != nil {
		t.Fatalf("RunWithContext() error = %v", err)
	}
	if !reader.probed || !reader.scanned {
		t.Fatalf("reader probed=%v scanned=%v, want both true", reader.probed, reader.scanned)
	}
}

func TestRunUnsupportedAppleMailStoreFailsBeforeUpload(t *testing.T) {
	uploader := &recordingUploader{}

	err := RunWithContext(context.Background(), Config{
		AppleMailStore: localmail.AppleMailStore{Layout: "future-mail"},
		Uploader:       uploader,
	})
	if err == nil {
		t.Fatalf("RunWithContext() error = nil, want unsupported-store failure")
	}
	if uploader.called {
		t.Fatalf("uploader was called for unsupported store")
	}
}

func TestRunRequiresWatermarkStoreBeforeUpload(t *testing.T) {
	uploader := &recordingUploader{}

	err := RunWithContext(context.Background(), Config{
		AppleMailStore: runAppleMailStoreFixture("macos15-sequoia", "inbox", "m101"),
		Uploader:       uploader,
	})
	if !errors.Is(err, ErrAppleMailSyncMissingWatermarkStore) {
		t.Fatalf("RunWithContext() error = %v, want ErrAppleMailSyncMissingWatermarkStore", err)
	}
	if uploader.called {
		t.Fatalf("uploader was called before watermark store was available")
	}
}

func TestRunUploadsReaderMessagesAndAdvancesWatermark(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	uploader := &recordingUploader{}

	err := RunWithContext(ctx, Config{
		AppleMailStore: runAppleMailStoreFixture("macos14-sonoma", "inbox", "m101"),
		MailboxID:      "inbox",
		WatermarkStore: store,
		Uploader:       uploader,
	})
	if err != nil {
		t.Fatalf("RunWithContext() error = %v", err)
	}
	if got := len(uploader.messages); got != 1 {
		t.Fatalf("uploaded messages = %d, want 1", got)
	}
	status, err := store.LoadStreamStatus(ctx, AppleMailSourceStream("work@example.test", "inbox"))
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if status.Cursor == nil || status.Cursor.Values["tie_breaker_message_id"] != "m101" {
		t.Fatalf("cursor = %#v, want advanced to m101", status.Cursor)
	}
}

func TestRunUsesCloudSyncClientWhenConfigured(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	cloud := &recordingCloudSyncRunner{
		result: cloudsync.RunResult{
			Progress:        cloudsync.Progress{State: cloudsync.RunStateSucceeded},
			ConnectionState: cloudsync.ConnectionStateConnected,
		},
	}
	uploader := &recordingUploader{}

	err := RunWithContext(ctx, Config{
		APIBaseURL:         "http://cloud.example.test",
		AppleMailStore:     runAppleMailStoreFixture("macos14-sonoma", "inbox", "m101"),
		MailboxID:          "inbox",
		WatermarkStore:     store,
		Uploader:           uploader,
		CloudSyncClient:    cloud,
		CloudSyncBatchSize: 100,
	})
	if err != nil {
		t.Fatalf("RunWithContext() error = %v", err)
	}
	if uploader.called {
		t.Fatal("legacy uploader was called, want cloudsync coordinator path")
	}
	if len(cloud.requests) != 1 {
		t.Fatalf("cloudsync Run calls = %d, want 1", len(cloud.requests))
	}
	req := cloud.requests[0]
	if req.APIBaseURL != "http://cloud.example.test" {
		t.Fatalf("APIBaseURL = %q, want configured cloud URL", req.APIBaseURL)
	}
	if req.BatchSize != 100 {
		t.Fatalf("BatchSize = %d, want configured cloud sync batch size", req.BatchSize)
	}
	if req.SourceStream != AppleMailSourceStream("work@example.test", "inbox") {
		t.Fatalf("SourceStream = %#v, want Apple Mail stream", req.SourceStream)
	}
	if len(req.Messages) != 1 || req.Messages[0].ClientMessageID == "" || req.Messages[0].ProposedCursor.Version == 0 {
		t.Fatalf("cloudsync messages = %#v, want normalized message with proposed cursor", req.Messages)
	}
	proposed, err := appleMailCursorEnvelope(localmail.AppleMailCursor{
		MailboxID:             "inbox",
		HighestRowID:          101,
		LastSourceTimestamp:   time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		TieBreakerMessageID:   "m101",
		IncludesCompoundParts: true,
	})
	if err != nil {
		t.Fatalf("appleMailCursorEnvelope() error = %v", err)
	}
	if !reflect.DeepEqual(req.Messages[0].ProposedCursor, proposed) {
		t.Fatalf("ProposedCursor = %#v, want scan cursor proposal %#v", req.Messages[0].ProposedCursor, proposed)
	}
}

func TestRunRejectsMultiMailboxDurableSync(t *testing.T) {
	err := RunWithContext(context.Background(), Config{
		AppleMailStore: localmail.AppleMailStore{
			Layout: "macos14-sonoma",
			Messages: []localmail.AppleMailRecord{
				runAppleMailRecord("inbox", "m101"),
				runAppleMailRecord("sent", "m102"),
			},
		},
		WatermarkStore: watermark.NewSQLiteStore(t.TempDir()),
		Uploader:       &recordingUploader{},
	})
	if !errors.Is(err, watermark.ErrRecoverableLocalState) {
		t.Fatalf("RunWithContext() error = %v, want recoverable local state for mixed mailbox run", err)
	}
}

type recordingAppleMailReader struct {
	store   localmail.AppleMailStore
	probed  bool
	scanned bool
}

func (r *recordingAppleMailReader) ProbeCompatibility(ctx context.Context, store localmail.AppleMailStore) (localmail.AppleMailCompatibilityReport, error) {
	r.probed = true
	return (localmail.AppleMailReader{}).ProbeCompatibility(ctx, store)
}

func (r *recordingAppleMailReader) Scan(ctx context.Context, request localmail.AppleMailScanRequest) (localmail.AppleMailScanResult, error) {
	r.scanned = true
	return (localmail.AppleMailReader{}).Scan(ctx, request)
}

type recordingUploader struct {
	called   bool
	messages []localmail.Message
}

type recordingCloudSyncRunner struct {
	requests []cloudsync.RunRequest
	result   cloudsync.RunResult
	err      error
}

func (r *recordingCloudSyncRunner) Run(_ context.Context, request cloudsync.RunRequest) (cloudsync.RunResult, error) {
	r.requests = append(r.requests, request)
	return r.result, r.err
}

func (u *recordingUploader) UploadMessages(messages []localmail.Message) ([]api.UploadResult, error) {
	u.called = true
	u.messages = append(u.messages, messages...)
	results := make([]api.UploadResult, 0, len(messages))
	for _, message := range messages {
		results = append(results, api.UploadResult{
			ClientMessageID: message.ClientMessageID,
			Status:          api.UploadStatusCreated,
		})
	}
	return results, nil
}

func runAppleMailStoreFixture(layout, mailboxID, sourceMessageID string) localmail.AppleMailStore {
	return localmail.AppleMailStore{
		Layout:   layout,
		Messages: []localmail.AppleMailRecord{runAppleMailRecord(mailboxID, sourceMessageID)},
	}
}

func runAppleMailRecord(mailboxID, sourceMessageID string) localmail.AppleMailRecord {
	return localmail.AppleMailRecord{
		RowID:           101,
		SourceAccount:   "work@example.test",
		SourceMailbox:   mailboxID,
		SourceMessageID: sourceMessageID,
		OccurredAt:      time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		From:            localmail.Address{Email: "customer@example.test"},
		To:              []localmail.Address{{Email: "work@example.test"}},
		BodyText:        "hello",
	}
}
