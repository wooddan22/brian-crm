package watermark

import (
	"context"
	"errors"
	"testing"
)

func TestSaveCursorValidationRejectsRecoverableLocalState(t *testing.T) {
	ctx := context.Background()
	stream := SourceStream{
		SourceSystem:   "apple_mail",
		SourceAccount:  "work@example.test",
		SourceStreamID: "mailbox:inbox",
	}
	validMail := testMailCursor("mailbox:inbox", "101", "2026-06-01T10:00:00Z", "m101")
	validMessage := testIMessageCursor("chat:abc", "3009", "2026-06-03T12:00:00Z", "guid-3009")

	tests := []struct {
		name   string
		stream SourceStream
		cursor CursorEnvelope
	}{
		{
			name:   "missing version",
			stream: stream,
			cursor: CursorEnvelope{SourceSystem: "apple_mail", Values: map[string]string{"mailbox_id": "mailbox:inbox"}},
		},
		{
			name:   "malformed flag",
			stream: stream,
			cursor: CursorEnvelope{Version: 1, SourceSystem: "apple_mail", Malformed: true, Values: validMail.Values},
		},
		{
			name:   "source-system mismatch",
			stream: stream,
			cursor: validMessage,
		},
		{
			name: "missing apple mail mailbox",
			stream: SourceStream{
				SourceSystem:   "apple_mail",
				SourceAccount:  "work@example.test",
				SourceStreamID: "mailbox:inbox",
			},
			cursor: withoutCursorField(validMail, "mailbox_id"),
		},
		{
			name: "missing apple mail highest row",
			stream: SourceStream{
				SourceSystem:   "apple_mail",
				SourceAccount:  "work@example.test",
				SourceStreamID: "mailbox:inbox",
			},
			cursor: withoutCursorField(validMail, "highest_rowid"),
		},
		{
			name: "missing apple mail timestamp",
			stream: SourceStream{
				SourceSystem:   "apple_mail",
				SourceAccount:  "work@example.test",
				SourceStreamID: "mailbox:inbox",
			},
			cursor: withoutCursorField(validMail, "last_source_timestamp"),
		},
		{
			name: "missing apple mail tie breaker",
			stream: SourceStream{
				SourceSystem:   "apple_mail",
				SourceAccount:  "work@example.test",
				SourceStreamID: "mailbox:inbox",
			},
			cursor: withoutCursorField(validMail, "tie_breaker_message_id"),
		},
		{
			name: "missing imessage stream identity",
			stream: SourceStream{
				SourceSystem:   "imessage",
				SourceAccount:  "+15551234567",
				SourceStreamID: "chat:abc",
			},
			cursor: withoutCursorField(validMessage, "stream_identity"),
		},
		{
			name: "missing imessage row",
			stream: SourceStream{
				SourceSystem:   "imessage",
				SourceAccount:  "+15551234567",
				SourceStreamID: "chat:abc",
			},
			cursor: withoutCursorField(validMessage, "highest_message_rowid"),
		},
		{
			name: "missing imessage timestamp",
			stream: SourceStream{
				SourceSystem:   "imessage",
				SourceAccount:  "+15551234567",
				SourceStreamID: "chat:abc",
			},
			cursor: withoutCursorField(validMessage, "last_source_timestamp"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewSQLiteStore(t.TempDir())
			err := store.SaveCursor(ctx, tt.stream, tt.cursor)
			if !errors.Is(err, ErrRecoverableLocalState) {
				t.Fatalf("SaveCursor() error = %v, want ErrRecoverableLocalState", err)
			}
		})
	}
}

func TestInitialCursorReturnsReaderInitialWhenNoDurableCursorExists(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	initial := testMailCursor("mailbox:inbox", "0", "1970-01-01T00:00:00Z", "0")

	got, err := store.InitialCursor(ctx, stream, initial)
	if err != nil {
		t.Fatalf("InitialCursor() error = %v", err)
	}
	assertTestCursorEqual(t, got, initial)
}

func TestSaveLoadCursorPersistsIndependentStreamKeys(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	items := []struct {
		stream SourceStream
		cursor CursorEnvelope
	}{
		{
			stream: SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"},
			cursor: testMailCursor("mailbox:inbox", "101", "2026-06-01T10:00:00Z", "m101"),
		},
		{
			stream: SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:sent"},
			cursor: testMailCursor("mailbox:sent", "205", "2026-06-02T11:00:00Z", "m205"),
		},
		{
			stream: SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:customer-a"},
			cursor: testIMessageCursor("chat:customer-a", "3009", "2026-06-03T12:00:00Z", "guid-3009"),
		},
		{
			stream: SourceStream{SourceSystem: "imessage", SourceAccount: "+15559876543", SourceStreamID: "chat:customer-a"},
			cursor: testIMessageCursor("chat:customer-a", "4010", "2026-06-03T13:00:00Z", "guid-4010"),
		},
	}

	for _, item := range items {
		if err := store.SaveCursor(ctx, item.stream, item.cursor); err != nil {
			t.Fatalf("SaveCursor(%#v) error = %v", item.stream, err)
		}
	}
	for _, item := range items {
		got, err := store.LoadCursor(ctx, item.stream)
		if err != nil {
			t.Fatalf("LoadCursor(%#v) error = %v", item.stream, err)
		}
		assertTestCursorEqual(t, got, item.cursor)
	}
}

func TestCursorPersistsAfterStoreRestart(t *testing.T) {
	ctx := context.Background()
	appDataDir := t.TempDir()
	stream := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	cursor := testIMessageCursor("chat:abc", "4221", "2026-06-04T09:00:00Z", "guid-4221")

	store := NewSQLiteStore(appDataDir)
	if err := store.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	got, err := restarted.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() after restart error = %v", err)
	}
	assertTestCursorEqual(t, got, cursor)
}

func testMailCursor(mailboxID, highestRowID, lastTimestamp, tieBreakerMessageID string) CursorEnvelope {
	return CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values: map[string]string{
			"mailbox_id":             mailboxID,
			"highest_rowid":          highestRowID,
			"last_source_timestamp":  lastTimestamp,
			"tie_breaker_message_id": tieBreakerMessageID,
		},
	}
}

func testIMessageCursor(streamIdentity, highestRowID, lastTimestamp, sourceGUID string) CursorEnvelope {
	return CursorEnvelope{
		Version:      1,
		SourceSystem: "imessage",
		Values: map[string]string{
			"stream_identity":       streamIdentity,
			"highest_message_rowid": highestRowID,
			"last_source_timestamp": lastTimestamp,
			"source_guid":           sourceGUID,
		},
	}
}

func withoutCursorField(cursor CursorEnvelope, field string) CursorEnvelope {
	cloned := CursorEnvelope{
		Version:      cursor.Version,
		SourceSystem: cursor.SourceSystem,
		Values:       map[string]string{},
		Malformed:    cursor.Malformed,
	}
	for key, value := range cursor.Values {
		cloned.Values[key] = value
	}
	delete(cloned.Values, field)
	return cloned
}

func assertTestCursorEqual(t *testing.T, got, want CursorEnvelope) {
	t.Helper()
	if got.Version != want.Version || got.SourceSystem != want.SourceSystem || got.Malformed != want.Malformed {
		t.Fatalf("cursor = %#v, want %#v", got, want)
	}
	if len(got.Values) != len(want.Values) {
		t.Fatalf("cursor values = %#v, want %#v", got.Values, want.Values)
	}
	for key, wantValue := range want.Values {
		if got.Values[key] != wantValue {
			t.Fatalf("cursor value %q = %q, want %q", key, got.Values[key], wantValue)
		}
	}
}
