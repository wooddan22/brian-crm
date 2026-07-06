package applemail

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
	clientsync "salesdeal/client/internal/sync"
	"salesdeal/client/internal/watermark"
)

func TestSyncPayloadForRecordChunkNormalizesMessagesAndKeepsCursorProposal(t *testing.T) {
	proposal := phase5Cursor("inbox", 102, "local-102")
	payload, err := syncPayloadForRecordChunk(context.Background(), RecordChunk{
		Records: []localmail.AppleMailRecord{
			phase5Record(101, "work@example.test", "inbox", "local-101"),
			phase5Record(102, "work@example.test", "inbox", "local-102"),
		},
	}, proposal)
	if err != nil {
		t.Fatalf("syncPayloadForRecordChunk() error = %v", err)
	}
	if len(payload.Messages) != 2 {
		t.Fatalf("messages = %#v, want two normalized messages", payload.Messages)
	}
	for idx, message := range payload.Messages {
		if message.SourceSystem != "apple_mail" || message.SourceKind != "email" || message.SourceAccount != "work@example.test" || message.SourceMailbox != "inbox" {
			t.Fatalf("message[%d] = %#v, want normalized Apple Mail source fields", idx, message)
		}
	}
	if !reflect.DeepEqual(payload.ProposedCursor, proposal) {
		t.Fatalf("ProposedCursor = %#v, want original chunk proposal %#v", payload.ProposedCursor, proposal)
	}
}

func TestAdapterRunSyncChunkAdvancesForCreatedDuplicateAndQuarantinedSafe(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		result string
	}{
		{name: "created", result: "created"},
		{name: "duplicate", result: "duplicate"},
		{name: "quarantined safe", result: "quarantined_safe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := watermark.NewSQLiteStore(t.TempDir())
			previous := phase5Cursor("inbox", 100, "m100")
			proposed := phase5Cursor("inbox", 101, "m101")
			phase5SeedCursor(t, store, "work@example.test", "inbox", previous)

			result, err := NewAdapter(store).RunSyncChunk(ctx, SyncChunkRequest{
				Messages:       phase5Messages("work@example.test", "inbox", "m101"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				Cloud: CloudOutcome{ItemResults: []ItemResult{
					{SourceMessageID: "m101", Result: tt.result},
				}},
			})
			if err != nil {
				t.Fatalf("RunSyncChunk() error = %v", err)
			}
			if !result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = false, want true")
			}
			phase5AssertCursor(t, result.Cursor, proposed)
			phase5AssertDurableCursor(t, store, "work@example.test", "inbox", proposed)
		})
	}
}

func TestAdapterRunSyncChunkRequestFailureAndUnsafeItemDoNotAdvance(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		cloud CloudOutcome
	}{
		{name: "request failure", cloud: CloudOutcome{RequestErr: errors.New("api unavailable")}},
		{name: "unsafe item", cloud: CloudOutcome{ItemResults: []ItemResult{{SourceMessageID: "m101", Result: "error"}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := watermark.NewSQLiteStore(t.TempDir())
			previous := phase5Cursor("inbox", 100, "m100")
			proposed := phase5Cursor("inbox", 101, "m101")
			phase5SeedCursor(t, store, "work@example.test", "inbox", previous)

			result, err := NewAdapter(store).RunSyncChunk(ctx, SyncChunkRequest{
				Messages:       phase5Messages("work@example.test", "inbox", "m101"),
				PreviousCursor: previous,
				ProposedCursor: proposed,
				Cloud:          tt.cloud,
			})
			if err == nil {
				t.Fatalf("RunSyncChunk() error = nil, want unsafe outcome")
			}
			if result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = true, want false")
			}
			phase5AssertCursor(t, result.Cursor, previous)
			phase5AssertDurableCursor(t, store, "work@example.test", "inbox", previous)
		})
	}
}

func TestPhase5SystemicScanFailuresDoNotAdvanceDurableWatermark(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		root    string
		wantErr string
	}{
		{
			name:    "unsupported",
			root:    newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{MissingCapabilities: []string{"messages.ROWID"}}),
			wantErr: localmail.AppleMailStatusUnsupportedStore,
		},
		{
			name:    "permission denied",
			root:    newExtractionSQLiteRoot(t, "macos14-sonoma", extractionFixture{SourceFailureKind: localmail.AppleMailStatusPermissionDenied}),
			wantErr: localmail.AppleMailStatusPermissionDenied,
		},
		{
			name:    "locked busy",
			root:    newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{SourceFailureKind: localmail.AppleMailStatusLockedOrBusy}),
			wantErr: localmail.AppleMailStatusLockedOrBusy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := watermark.NewSQLiteStore(t.TempDir())
			previous := phase5Cursor("inbox", 100, "m100")
			phase5SeedCursor(t, store, "work@example.test", "inbox", previous)

			result, err := NewAdapter(store).Scan(ctx, ScanRequest{Root: tt.root, BatchSize: 100})
			if err == nil || !result.Recoverable || result.ErrorKind != tt.wantErr {
				t.Fatalf("Scan() result=%#v error=%v, want recoverable %s", result, err, tt.wantErr)
			}
			if result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = true, want false")
			}
			phase5AssertDurableCursor(t, store, "work@example.test", "inbox", previous)
		})
	}
}

func phase5Record(rowID int64, account, mailbox, sourceID string) localmail.AppleMailRecord {
	return localmail.AppleMailRecord{
		RowID:           rowID,
		SourceAccount:   account,
		SourceMailbox:   mailbox,
		SourceMessageID: sourceID,
		OccurredAt:      phase5Time(rowID),
		Subject:         "Phase 5 " + sourceID,
		From:            localmail.Address{Email: "customer@example.test"},
		To:              []localmail.Address{{Email: account}},
		BodyText:        "Body for " + sourceID,
	}
}

func phase5Messages(account, mailbox string, ids ...string) []localmail.Message {
	messages := make([]localmail.Message, 0, len(ids))
	for idx, id := range ids {
		messages = append(messages, localmail.Message{
			ClientMessageID:  "apple_mail:" + account + ":" + mailbox + ":" + id,
			SourceSystem:     "apple_mail",
			SourceAccount:    account,
			SourceMailbox:    mailbox,
			SourceMessageID:  id,
			SourceKind:       "email",
			SourceOccurredAt: phase5Time(int64(idx + 1)).Format(time.RFC3339Nano),
		})
	}
	return messages
}

func phase5Cursor(mailbox string, rowID int64, tieBreaker string) localmail.AppleMailCursor {
	return localmail.AppleMailCursor{
		MailboxID:             mailbox,
		HighestRowID:          rowID,
		LastSourceTimestamp:   phase5Time(rowID),
		TieBreakerMessageID:   tieBreaker,
		IncludesCompoundParts: true,
	}
}

func phase5Time(offset int64) time.Time {
	return time.Date(2026, 6, 20, 12, 0, int(offset%60), 0, time.UTC)
}

func phase5SeedCursor(t *testing.T, store watermark.Store, account, mailbox string, cursor localmail.AppleMailCursor) {
	t.Helper()
	if err := store.SaveCursor(context.Background(), clientsync.AppleMailSourceStream(account, mailbox), phase5CursorEnvelope(cursor)); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
}

func phase5AssertDurableCursor(t *testing.T, store watermark.Store, account, mailbox string, want localmail.AppleMailCursor) {
	t.Helper()
	envelope, err := store.LoadCursor(context.Background(), clientsync.AppleMailSourceStream(account, mailbox))
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	phase5AssertCursorEnvelope(t, envelope, want)
}

func phase5AssertCursorEnvelope(t *testing.T, got watermark.CursorEnvelope, want localmail.AppleMailCursor) {
	t.Helper()
	if got.Version != 1 || got.SourceSystem != "apple_mail" ||
		got.Values["mailbox_id"] != want.MailboxID ||
		got.Values["highest_rowid"] != strconvFormatInt(want.HighestRowID) ||
		got.Values["last_source_timestamp"] != want.LastSourceTimestamp.UTC().Format(time.RFC3339Nano) ||
		got.Values["tie_breaker_message_id"] != want.TieBreakerMessageID ||
		got.Values["includes_compound_parts"] != "true" {
		t.Fatalf("cursor envelope = %#v, want cursor %#v", got, want)
	}
}

func phase5AssertCursor(t *testing.T, got, want localmail.AppleMailCursor) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cursor = %#v, want %#v", got, want)
	}
}

func phase5CursorEnvelope(cursor localmail.AppleMailCursor) watermark.CursorEnvelope {
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values: map[string]string{
			"mailbox_id":              cursor.MailboxID,
			"highest_rowid":           strconvFormatInt(cursor.HighestRowID),
			"last_source_timestamp":   cursor.LastSourceTimestamp.UTC().Format(time.RFC3339Nano),
			"tie_breaker_message_id":  cursor.TieBreakerMessageID,
			"includes_compound_parts": "true",
		},
	}
}

func strconvFormatInt(value int64) string {
	return strconv.FormatInt(value, 10)
}
