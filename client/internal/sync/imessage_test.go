package sync

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

func TestRunIMessageSyncChunkRequestFailureDoesNotAdvance(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testIMessageSyncCursor(100, "m100")
	proposed := testIMessageSyncCursor(103, "m103")
	seedIMessageSyncCursor(t, store, "local-device:imessage", previous)

	result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101", "m102", "m103"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud:          IMessageCloudOutcome{RequestErr: errors.New("cloud unavailable")},
	})
	if !errors.Is(err, ErrIMessageSyncUnsafeOutcome) {
		t.Fatalf("RunIMessageSyncChunk() error = %v, want ErrIMessageSyncUnsafeOutcome", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertIMessageSyncCursor(t, result.Cursor, previous)
	assertIMessageSyncDurableCursor(t, store, "local-device:imessage", previous)
}

func TestRunIMessageSyncChunkUnsafeItemResultDoesNotAdvance(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testIMessageSyncCursor(100, "m100")
	proposed := testIMessageSyncCursor(103, "m103")
	seedIMessageSyncCursor(t, store, "local-device:imessage", previous)

	result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101", "m102", "m103"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: IMessageCloudOutcome{ItemResults: []IMessageItemResult{
			{SourceMessageID: "m101", Result: "created"},
			{SourceMessageID: "m102", Result: "error"},
			{SourceMessageID: "m103", Result: "created"},
		}},
	})
	if !errors.Is(err, ErrIMessageSyncUnsafeOutcome) {
		t.Fatalf("RunIMessageSyncChunk() error = %v, want ErrIMessageSyncUnsafeOutcome", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertIMessageSyncCursor(t, result.Cursor, previous)
	assertIMessageSyncDurableCursor(t, store, "local-device:imessage", previous)
}

func TestRunIMessageSyncChunkAdvancesForCreatedAndDuplicateResults(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		results []IMessageItemResult
	}{
		{
			name: "created",
			results: []IMessageItemResult{
				{SourceMessageID: "m101", Result: "created"},
				{SourceMessageID: "m102", Result: "created"},
			},
		},
		{
			name: "created and duplicate",
			results: []IMessageItemResult{
				{SourceMessageID: "m101", Result: "created"},
				{SourceMessageID: "m102", Result: "duplicate"},
			},
		},
		{
			name: "duplicate replay",
			results: []IMessageItemResult{
				{SourceMessageID: "m101", Result: "duplicate"},
				{SourceMessageID: "m102", Result: "duplicate"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := watermark.NewSQLiteStore(t.TempDir())
			previous := testIMessageSyncCursor(100, "m100")
			proposed := testIMessageSyncCursor(102, "m102")

			result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
				Store:          store,
				Communications: testIMessageSyncCommunications("local-device:imessage", "m101", "m102"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				Cloud:          IMessageCloudOutcome{ItemResults: tt.results},
			})
			if err != nil {
				t.Fatalf("RunIMessageSyncChunk() error = %v", err)
			}
			if !result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = false, want true")
			}
			assertIMessageSyncCursor(t, result.Cursor, proposed)
			assertIMessageSyncDurableCursor(t, store, "local-device:imessage", proposed)
		})
	}
}

func TestRunIMessageSyncChunkInvalidResultPassesQuarantineToWatermarkStore(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testIMessageSyncCursor(100, "m100")
	proposed := testIMessageSyncCursor(101, "m101")

	result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: IMessageCloudOutcome{ItemResults: []IMessageItemResult{
			{SourceMessageID: "m101", Result: "invalid"},
		}},
		Quarantines: []watermark.QuarantineRecord{{
			SourceMessageID:   "m101",
			SourceIdentity:    "imessage:local-device:imessage:global:m101",
			ValidationDetails: "invalid payload",
			Diagnostics:       "sanitized invalid imessage item",
		}},
	})
	if err != nil {
		t.Fatalf("RunIMessageSyncChunk() error = %v", err)
	}
	if !result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = false, want true")
	}
	status, err := store.LoadStreamStatus(ctx, IMessageSourceStream("local-device:imessage"))
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if len(status.Quarantines) != 1 || status.Quarantines[0].SourceMessageID != "m101" {
		t.Fatalf("quarantines = %#v, want m101", status.Quarantines)
	}
	assertIMessageSyncCursor(t, result.Cursor, proposed)
}

func TestRunIMessageSyncChunkValidatesCursorEnvelope(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testIMessageSyncCursor(100, "m100")
	proposed := testIMessageSyncCursor(101, "")

	result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: IMessageCloudOutcome{ItemResults: []IMessageItemResult{
			{SourceMessageID: "m101", Result: "created"},
		}},
	})
	if !errors.Is(err, watermark.ErrRecoverableLocalState) {
		t.Fatalf("RunIMessageSyncChunk() error = %v, want ErrRecoverableLocalState", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertIMessageSyncCursor(t, result.Cursor, previous)
}

func TestIMessageSourceStreamUsesGlobalStreamKey(t *testing.T) {
	stream := IMessageSourceStream(" local-device:imessage ")
	if stream.SourceSystem != "imessage" {
		t.Fatalf("SourceSystem = %q, want imessage", stream.SourceSystem)
	}
	if stream.SourceAccount != "local-device:imessage" {
		t.Fatalf("SourceAccount = %q, want trimmed account", stream.SourceAccount)
	}
	if stream.SourceStreamID != "global" {
		t.Fatalf("SourceStreamID = %q, want global", stream.SourceStreamID)
	}
}

func TestRunIMessageSyncChunkScanFailuresDoNotAdvance(t *testing.T) {
	ctx := context.Background()
	failures := []struct {
		name  string
		store localmail.IMessageStore
	}{
		{name: "unsupported", store: localmail.IMessageStore{Layout: "unknown"}},
		{name: "permission", store: localmail.IMessageStore{Layout: "macos14-sonoma-messages", PermissionDenied: true}},
	}

	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			watermarkStore := watermark.NewSQLiteStore(t.TempDir())
			previous := testIMessageSyncCursor(100, "m100")
			proposed := testIMessageSyncCursor(101, "m101")
			seedIMessageSyncCursor(t, watermarkStore, "local-device:imessage", previous)
			_, scanErr := (localmail.IMessageReader{}).Scan(ctx, localmail.IMessageScanRequest{Store: tt.store})
			if scanErr == nil {
				t.Fatalf("Scan() error = nil, want source failure")
			}

			result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
				Store:          watermarkStore,
				Communications: testIMessageSyncCommunications("local-device:imessage", "m101"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				ScanErr:        scanErr,
				Cloud: IMessageCloudOutcome{ItemResults: []IMessageItemResult{
					{SourceMessageID: "m101", Result: "created"},
				}},
			})
			if !errors.Is(err, ErrIMessageSyncSourceFailure) {
				t.Fatalf("RunIMessageSyncChunk() error = %v, want ErrIMessageSyncSourceFailure", err)
			}
			if result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = true, want false")
			}
			assertIMessageSyncCursor(t, result.Cursor, previous)
			assertIMessageSyncDurableCursor(t, watermarkStore, "local-device:imessage", previous)
		})
	}
}

func TestRunIMessageSyncChunkDiagnosticsArePrivacySafe(t *testing.T) {
	ctx := context.Background()
	store := watermark.NewSQLiteStore(t.TempDir())
	previous := testIMessageSyncCursor(100, "m100")
	proposed := testIMessageSyncCursor(101, "m101")
	seedIMessageSyncCursor(t, store, "local-device:imessage", previous)

	result, err := RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		Cloud: IMessageCloudOutcome{
			RequestErr: errors.New("Customer iMessage secret /Users/person/Library/Messages/Attachments/secret.png Bearer raw-token PAIR-SECRET unrelated chat.db content"),
		},
	})
	if !errors.Is(err, ErrIMessageSyncUnsafeOutcome) {
		t.Fatalf("RunIMessageSyncChunk() error = %v, want ErrIMessageSyncUnsafeOutcome", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
	assertNoPrivateIMessageSyncDiagnostic(t, err.Error())

	sourceFailure := errors.New("message text Customer iMessage secret /Users/person/Library/Messages/Attachments/secret.png Bearer raw-token PAIR-SECRET unrelated chat.db content")
	result, err = RunIMessageSyncChunk(ctx, IMessageSyncChunkRequest{
		Store:          store,
		Communications: testIMessageSyncCommunications("local-device:imessage", "m101"),
		PreviousCursor: previous,
		ProposedCursor: proposed,
		ScanErr:        sourceFailure,
	})
	if !errors.Is(err, ErrIMessageSyncSourceFailure) {
		t.Fatalf("RunIMessageSyncChunk() source failure error = %v, want ErrIMessageSyncSourceFailure", err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("source failure WatermarkAdvanced = true, want false")
	}
	assertNoPrivateIMessageSyncDiagnostic(t, err.Error())
}

func testIMessageSyncCommunications(account string, ids ...string) []localmail.IMessageCommunication {
	communications := make([]localmail.IMessageCommunication, 0, len(ids))
	for _, id := range ids {
		communications = append(communications, localmail.IMessageCommunication{
			SourceSystem:     "imessage",
			SourceKind:       "message",
			SourceAccount:    account,
			SourceMessageID:  id,
			SourceOccurredAt: testIMessageSyncTime(int64(len(communications) + 1)).Format(time.RFC3339Nano),
		})
	}
	return communications
}

func assertNoPrivateIMessageSyncDiagnostic(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{
		"Customer iMessage secret",
		"/Users/person/Library/Messages/Attachments",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"unrelated chat.db content",
	} {
		if strings.Contains(surface, forbidden) {
			t.Fatalf("sync diagnostic leaked %q in %q", forbidden, surface)
		}
	}
}

func testIMessageSyncCursor(rowID int64, tieBreaker string) localmail.IMessageCursor {
	return localmail.IMessageCursor{
		HighestRowID:        rowID,
		LastSourceTimestamp: testIMessageSyncTime(rowID),
		TieBreakerIdentity:  tieBreaker,
	}
}

func testIMessageSyncTime(offset int64) time.Time {
	return time.Date(2026, 6, 15, 10, 0, int(offset%60), 0, time.UTC)
}

func assertIMessageSyncCursor(t *testing.T, got, want localmail.IMessageCursor) {
	t.Helper()
	if got.HighestRowID != want.HighestRowID ||
		!got.LastSourceTimestamp.Equal(want.LastSourceTimestamp) ||
		got.TieBreakerIdentity != want.TieBreakerIdentity {
		t.Fatalf("cursor = %#v, want %#v", got, want)
	}
}

func assertIMessageSyncDurableCursor(t *testing.T, store watermark.Store, account string, want localmail.IMessageCursor) {
	t.Helper()
	gotEnvelope, err := store.LoadCursor(context.Background(), IMessageSourceStream(account))
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	got, err := iMessageCursorFromEnvelope(gotEnvelope)
	if err != nil {
		t.Fatalf("iMessageCursorFromEnvelope() error = %v", err)
	}
	assertIMessageSyncCursor(t, got, want)
}

func seedIMessageSyncCursor(t *testing.T, store watermark.Store, account string, cursor localmail.IMessageCursor) {
	t.Helper()
	envelope, err := iMessageCursorEnvelope(cursor)
	if err != nil {
		t.Fatalf("iMessageCursorEnvelope() error = %v", err)
	}
	if err := store.SaveCursor(context.Background(), IMessageSourceStream(account), envelope); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
}
