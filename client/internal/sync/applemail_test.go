package sync

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

func TestRunAppleMailSyncChunkRequestFailureDoesNotAdvance(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testAppleMailSyncCursor("inbox", 100, "m100")
	proposed := testAppleMailSyncCursor("inbox", 103, "m103")
	seedAppleMailSyncCursor(t, store, "work@example.test", "inbox", previous)

	result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
		Store:          store,
		Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101", "m102", "m103"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud:          AppleMailCloudOutcome{RequestErr: errors.New("cloud unavailable")},
	})
	if !errors.Is(err, ErrAppleMailSyncUnsafeOutcome) {
		t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncUnsafeOutcome", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertAppleMailSyncCursor(t, result.Cursor, previous)
	assertAppleMailSyncDurableCursor(t, store, "work@example.test", "inbox", previous)
}

func TestRunAppleMailSyncChunkUnsafeItemResultDoesNotAdvance(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testAppleMailSyncCursor("inbox", 100, "m100")
	proposed := testAppleMailSyncCursor("inbox", 103, "m103")
	seedAppleMailSyncCursor(t, store, "work@example.test", "inbox", previous)

	result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
		Store:          store,
		Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101", "m102", "m103"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
			{SourceMessageID: "m101", Result: "created"},
			{SourceMessageID: "m102", Result: "error"},
			{SourceMessageID: "m103", Result: "created"},
		}},
	})
	if !errors.Is(err, ErrAppleMailSyncUnsafeOutcome) {
		t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncUnsafeOutcome", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertAppleMailSyncCursor(t, result.Cursor, previous)
	assertAppleMailSyncDurableCursor(t, store, "work@example.test", "inbox", previous)
}

func TestRunAppleMailSyncChunkAdvancesForCreatedAndDuplicateResults(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		results []AppleMailItemResult
	}{
		{
			name: "created",
			results: []AppleMailItemResult{
				{SourceMessageID: "m101", Result: "created"},
				{SourceMessageID: "m102", Result: "created"},
			},
		},
		{
			name: "created and duplicate",
			results: []AppleMailItemResult{
				{SourceMessageID: "m101", Result: "created"},
				{SourceMessageID: "m102", Result: "duplicate"},
			},
		},
		{
			name: "duplicate replay",
			results: []AppleMailItemResult{
				{SourceMessageID: "m101", Result: "duplicate"},
				{SourceMessageID: "m102", Result: "duplicate"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := watermark.NewSQLiteStore(t.TempDir())
			previous := testAppleMailSyncCursor("inbox", 100, "m100")
			proposed := testAppleMailSyncCursor("inbox", 102, "m102")

			result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
				Store:          store,
				Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101", "m102"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				Cloud:          AppleMailCloudOutcome{ItemResults: tt.results},
			})
			if err != nil {
				t.Fatalf("RunAppleMailSyncChunk() error = %v", err)
			}
			if !result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = false, want true")
			}
			assertAppleMailSyncCursor(t, result.Cursor, proposed)
			assertAppleMailSyncDurableCursor(t, store, "work@example.test", "inbox", proposed)
		})
	}
}

func TestRunAppleMailSyncChunkInvalidResultPassesQuarantineToWatermarkStore(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testAppleMailSyncCursor("inbox", 100, "m100")
	proposed := testAppleMailSyncCursor("inbox", 101, "m101")

	result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
		Store:          store,
		Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
			{SourceMessageID: "m101", Result: "invalid"},
		}},
		Quarantines: []watermark.QuarantineRecord{{
			SourceMessageID:   "m101",
			SourceIdentity:    "apple_mail:work@example.test:inbox:m101",
			ValidationDetails: "missing recipient",
			Diagnostics:       "sanitized invalid apple_mail item",
		}},
	})
	if err != nil {
		t.Fatalf("RunAppleMailSyncChunk() error = %v", err)
	}
	if !result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = false, want true")
	}
	status, err := store.LoadStreamStatus(ctx, AppleMailSourceStream("work@example.test", "inbox"))
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if len(status.Quarantines) != 1 || status.Quarantines[0].SourceMessageID != "m101" {
		t.Fatalf("quarantines = %#v, want m101", status.Quarantines)
	}
	assertAppleMailSyncCursor(t, result.Cursor, proposed)
}

func TestRunAppleMailSyncChunkValidatesCursorEnvelope(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testAppleMailSyncCursor("inbox", 100, "m100")
	proposed := testAppleMailSyncCursor("", 101, "m101")

	result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
		Store:          store,
		Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
			{SourceMessageID: "m101", Result: "created"},
		}},
	})
	if !errors.Is(err, watermark.ErrRecoverableLocalState) {
		t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrRecoverableLocalState", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertAppleMailSyncCursor(t, result.Cursor, previous)
}

func TestRunAppleMailSyncChunkScanFailuresDoNotAdvance(t *testing.T) {
	ctx := context.Background()
	failures := []struct {
		name  string
		store localmail.AppleMailStore
	}{
		{name: "unsupported", store: localmail.AppleMailStore{Layout: "unknown"}},
		{name: "permission", store: localmail.AppleMailStore{Layout: "macos14-sonoma", PermissionDenied: true}},
		{name: "locked busy", store: localmail.AppleMailStore{Layout: "macos15-sequoia", LockedOrBusy: true}},
	}

	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			watermarkStore := watermark.NewSQLiteStore(t.TempDir())
			previous := testAppleMailSyncCursor("inbox", 100, "m100")
			proposed := testAppleMailSyncCursor("inbox", 101, "m101")
			seedAppleMailSyncCursor(t, watermarkStore, "work@example.test", "inbox", previous)
			_, scanErr := (localmail.AppleMailReader{}).Scan(ctx, localmail.AppleMailScanRequest{Store: tt.store})
			if scanErr == nil {
				t.Fatalf("Scan() error = nil, want source failure")
			}

			result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
				Store:          watermarkStore,
				Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				ScanErr:        scanErr,
				Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
					{SourceMessageID: "m101", Result: "created"},
				}},
			})
			if !errors.Is(err, ErrAppleMailSyncSourceFailure) {
				t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncSourceFailure", err)
			}
			if result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = true, want false")
			}
			assertAppleMailSyncCursor(t, result.Cursor, previous)
			assertAppleMailSyncDurableCursor(t, watermarkStore, "work@example.test", "inbox", previous)
		})
	}
}

func TestAppleMailCloudOutcomeFromUploadResultsMapsAPIResults(t *testing.T) {
	messages := []localmail.Message{
		{ClientMessageID: "client-created", SourceMessageID: "source-created"},
		{ClientMessageID: "client-duplicate", SourceMessageID: "source-duplicate"},
		{ClientMessageID: "client-invalid", SourceMessageID: "source-invalid"},
		{ClientMessageID: "client-error", SourceMessageID: "source-error"},
	}

	outcome := AppleMailCloudOutcomeFromUploadResults(messages, []api.UploadResult{
		{ClientMessageID: "client-created", Status: api.UploadStatusCreated},
		{ClientMessageID: "client-duplicate", Status: api.UploadStatusDuplicate},
		{ClientMessageID: "client-invalid", Status: api.UploadStatusInvalid},
		{ClientMessageID: "client-error", Status: api.UploadStatusError},
	}, nil)

	want := []AppleMailItemResult{
		{SourceMessageID: "source-created", Result: "created"},
		{SourceMessageID: "source-duplicate", Result: "duplicate"},
		{SourceMessageID: "source-invalid", Result: "invalid"},
		{SourceMessageID: "source-error", Result: "error"},
	}
	if len(outcome.ItemResults) != len(want) {
		t.Fatalf("item results = %#v, want %#v", outcome.ItemResults, want)
	}
	for idx := range want {
		if outcome.ItemResults[idx] != want[idx] {
			t.Fatalf("item result %d = %#v, want %#v", idx, outcome.ItemResults[idx], want[idx])
		}
	}
}

func TestRunAppleMailSyncChunkSanitizesFailureDiagnostics(t *testing.T) {
	ctx := context.Background()
	previous := testAppleMailSyncCursor("inbox", 100, "m100")
	proposed := testAppleMailSyncCursor("inbox", 101, "m101")
	forbiddenDetail := "Customer body secret should not appear Authorization: Bearer raw-token PAIR-SECRET Message-ID: <privacy@example.test>"

	t.Run("request failure", func(t *testing.T) {
		store := watermark.NewSQLiteStore(t.TempDir())
		result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
			Store:          store,
			Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101"),
			PreviousCursor: previous,
			ProposedCursor: proposed,
			Cloud:          AppleMailCloudOutcome{RequestErr: errors.New(forbiddenDetail)},
		})
		if !errors.Is(err, ErrAppleMailSyncUnsafeOutcome) {
			t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncUnsafeOutcome", err)
		}
		if result.WatermarkAdvanced {
			t.Fatalf("WatermarkAdvanced = true, want false")
		}
		assertAppleMailSyncNoForbiddenDiagnostics(t, err.Error())
	})

	t.Run("scan failure", func(t *testing.T) {
		store := watermark.NewSQLiteStore(t.TempDir())
		result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
			Store:          store,
			Messages:       testAppleMailSyncMessages("work@example.test", "inbox", "m101"),
			PreviousCursor: previous,
			ProposedCursor: proposed,
			ScanErr:        errors.New(forbiddenDetail),
			Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
				{SourceMessageID: "m101", Result: "created"},
			}},
		})
		if !errors.Is(err, ErrAppleMailSyncSourceFailure) {
			t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncSourceFailure", err)
		}
		if result.WatermarkAdvanced {
			t.Fatalf("WatermarkAdvanced = true, want false")
		}
		assertAppleMailSyncNoForbiddenDiagnostics(t, err.Error())
	})

	t.Run("unsafe item", func(t *testing.T) {
		store := watermark.NewSQLiteStore(t.TempDir())
		result, err := RunAppleMailSyncChunk(ctx, AppleMailSyncChunkRequest{
			Store: store,
			Messages: []localmail.Message{{
				ClientMessageID:  "apple_mail:work@example.test:inbox:m101",
				SourceSystem:     "apple_mail",
				SourceAccount:    "work@example.test",
				SourceMailbox:    "inbox",
				SourceMessageID:  "Message-ID: <privacy@example.test>",
				SourceOccurredAt: testAppleMailSyncTime(101).Format(time.RFC3339Nano),
			}},
			PreviousCursor: previous,
			ProposedCursor: proposed,
			Cloud: AppleMailCloudOutcome{ItemResults: []AppleMailItemResult{
				{SourceMessageID: "Message-ID: <privacy@example.test>", Result: "error Bearer raw-token PAIR-SECRET"},
			}},
		})
		if !errors.Is(err, ErrAppleMailSyncUnsafeOutcome) {
			t.Fatalf("RunAppleMailSyncChunk() error = %v, want ErrAppleMailSyncUnsafeOutcome", err)
		}
		if result.WatermarkAdvanced {
			t.Fatalf("WatermarkAdvanced = true, want false")
		}
		assertAppleMailSyncNoForbiddenDiagnostics(t, err.Error())
	})
}

func testAppleMailSyncMessages(account, mailbox string, ids ...string) []localmail.Message {
	messages := make([]localmail.Message, 0, len(ids))
	for _, id := range ids {
		messages = append(messages, localmail.Message{
			ClientMessageID:  "apple_mail:" + account + ":" + mailbox + ":" + id,
			SourceSystem:     "apple_mail",
			SourceAccount:    account,
			SourceMailbox:    mailbox,
			SourceMessageID:  id,
			SourceOccurredAt: testAppleMailSyncTime(int64(len(messages) + 1)).Format(time.RFC3339Nano),
		})
	}
	return messages
}

func assertAppleMailSyncNoForbiddenDiagnostics(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{
		"Customer body secret",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"Message-ID:",
		"Authorization:",
	} {
		if strings.Contains(surface, forbidden) {
			t.Fatalf("diagnostic surface leaked %q in %q", forbidden, surface)
		}
	}
}

func testAppleMailSyncCursor(mailbox string, rowID int64, tieBreaker string) localmail.AppleMailCursor {
	return localmail.AppleMailCursor{
		MailboxID:             mailbox,
		HighestRowID:          rowID,
		LastSourceTimestamp:   testAppleMailSyncTime(rowID),
		TieBreakerMessageID:   tieBreaker,
		IncludesCompoundParts: true,
	}
}

func testAppleMailSyncTime(offset int64) time.Time {
	return time.Date(2026, 6, 15, 10, 0, int(offset%60), 0, time.UTC)
}

func assertAppleMailSyncCursor(t *testing.T, got, want localmail.AppleMailCursor) {
	t.Helper()
	if got.MailboxID != want.MailboxID ||
		got.HighestRowID != want.HighestRowID ||
		!got.LastSourceTimestamp.Equal(want.LastSourceTimestamp) ||
		got.TieBreakerMessageID != want.TieBreakerMessageID ||
		got.IncludesCompoundParts != want.IncludesCompoundParts {
		t.Fatalf("cursor = %#v, want %#v", got, want)
	}
}

func assertAppleMailSyncDurableCursor(t *testing.T, store watermark.Store, account, mailbox string, want localmail.AppleMailCursor) {
	t.Helper()
	gotEnvelope, err := store.LoadCursor(context.Background(), AppleMailSourceStream(account, mailbox))
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	got, err := appleMailCursorFromEnvelope(gotEnvelope)
	if err != nil {
		t.Fatalf("appleMailCursorFromEnvelope() error = %v", err)
	}
	assertAppleMailSyncCursor(t, got, want)
}

func seedAppleMailSyncCursor(t *testing.T, store watermark.Store, account, mailbox string, cursor localmail.AppleMailCursor) {
	t.Helper()
	envelope, err := appleMailCursorEnvelope(cursor)
	if err != nil {
		t.Fatalf("appleMailCursorEnvelope() error = %v", err)
	}
	if err := store.SaveCursor(context.Background(), AppleMailSourceStream(account, mailbox), envelope); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
}
