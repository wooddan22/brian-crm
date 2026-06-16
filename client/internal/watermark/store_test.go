package watermark

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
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

func TestAdvanceAfterBatchAdvancesForCreatedAndDuplicateResults(t *testing.T) {
	ctx := context.Background()
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}

	tests := []struct {
		name    string
		results []ItemResult
	}{
		{
			name:    "created only",
			results: []ItemResult{{SourceMessageID: "m101", Result: ItemResultCreated}, {SourceMessageID: "m102", Result: ItemResultCreated}},
		},
		{
			name:    "created and duplicate",
			results: []ItemResult{{SourceMessageID: "m101", Result: ItemResultCreated}, {SourceMessageID: "m102", Result: ItemResultDuplicate}},
		},
		{
			name:    "duplicate only replay",
			results: []ItemResult{{SourceMessageID: "m101", Result: ItemResultDuplicate}, {SourceMessageID: "m102", Result: ItemResultDuplicate}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewSQLiteStore(t.TempDir())
			previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
			proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
			if err := store.SaveCursor(ctx, stream, previous); err != nil {
				t.Fatalf("SaveCursor() error = %v", err)
			}

			result, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
				Stream:         stream,
				ExpectedCursor: previous,
				ProposedCursor: proposed,
				ItemResults:    tt.results,
			})
			if err != nil {
				t.Fatalf("AdvanceAfterBatch() error = %v", err)
			}
			if !result.Advanced {
				t.Fatalf("Advanced = false, want true")
			}
			assertTestCursorEqual(t, result.Cursor, proposed)
			got, err := store.LoadCursor(ctx, stream)
			if err != nil {
				t.Fatalf("LoadCursor() error = %v", err)
			}
			assertTestCursorEqual(t, got, proposed)
		})
	}
}

func TestAdvanceAfterBatchUnsafeOutcomesPreservePreviousCursor(t *testing.T) {
	ctx := context.Background()
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}

	tests := []struct {
		name    string
		attempt BatchAdvance
	}{
		{name: "item error", attempt: BatchAdvance{ItemResults: []ItemResult{{SourceMessageID: "m101", Result: ItemResultCreated}, {SourceMessageID: "m102", Result: ItemResultError}}}},
		{name: "request failure", attempt: BatchAdvance{RequestErr: errors.New("request failed")}},
		{name: "timeout", attempt: BatchAdvance{TimedOut: true}},
		{name: "unknown result", attempt: BatchAdvance{ItemResults: []ItemResult{{SourceMessageID: "m101", Result: ItemResultUnknown}}}},
		{name: "unrecognized result", attempt: BatchAdvance{ItemResults: []ItemResult{{SourceMessageID: "m101", Result: ItemResultStatus("rate_limited")}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewSQLiteStore(t.TempDir())
			previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
			proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
			if err := store.SaveCursor(ctx, stream, previous); err != nil {
				t.Fatalf("SaveCursor() error = %v", err)
			}
			tt.attempt.Stream = stream
			tt.attempt.ExpectedCursor = previous
			tt.attempt.ProposedCursor = proposed

			result, err := store.AdvanceAfterBatch(ctx, tt.attempt)
			if err != nil {
				t.Fatalf("AdvanceAfterBatch() error = %v, want nil no-op for unsafe cloud outcome", err)
			}
			if result.Advanced {
				t.Fatalf("Advanced = true, want false")
			}
			assertTestCursorEqual(t, result.Cursor, previous)
			got, err := store.LoadCursor(ctx, stream)
			if err != nil {
				t.Fatalf("LoadCursor() error = %v", err)
			}
			assertTestCursorEqual(t, got, previous)
		})
	}
}

func TestAdvanceAfterBatchInvalidRequiresMatchingCompleteQuarantine(t *testing.T) {
	ctx := context.Background()
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}

	tests := []struct {
		name       string
		quarantine []QuarantineRecord
		wantErr    bool
	}{
		{
			name: "matching complete quarantine",
			quarantine: []QuarantineRecord{{
				SourceMessageID:   "m111",
				SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
				ValidationDetails: "missing recipient",
				Diagnostics:       "rowid=111 reason=missing_recipient",
			}},
		},
		{name: "missing quarantine", wantErr: true},
		{
			name:       "wrong quarantine message",
			quarantine: []QuarantineRecord{{SourceMessageID: "m999", SourceIdentity: "m999", ValidationDetails: "invalid", Diagnostics: "sanitized"}},
			wantErr:    true,
		},
		{
			name:       "incomplete quarantine",
			quarantine: []QuarantineRecord{{SourceMessageID: "m111", SourceIdentity: "m111", ValidationDetails: "invalid"}},
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewSQLiteStore(t.TempDir())
			previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
			proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
			if err := store.SaveCursor(ctx, stream, previous); err != nil {
				t.Fatalf("SaveCursor() error = %v", err)
			}

			result, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
				Stream:         stream,
				ExpectedCursor: previous,
				ProposedCursor: proposed,
				ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
				Quarantines:    tt.quarantine,
			})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("AdvanceAfterBatch() error = nil, want error")
				}
				if result.Advanced {
					t.Fatalf("Advanced = true, want false")
				}
				got, loadErr := store.LoadCursor(ctx, stream)
				if loadErr != nil {
					t.Fatalf("LoadCursor() error = %v", loadErr)
				}
				assertTestCursorEqual(t, got, previous)
				return
			}
			if err != nil {
				t.Fatalf("AdvanceAfterBatch() error = %v", err)
			}
			if !result.Advanced {
				t.Fatalf("Advanced = false, want true")
			}
			assertTestCursorEqual(t, result.Cursor, proposed)
			status, err := store.LoadStreamStatus(ctx, stream)
			if err != nil {
				t.Fatalf("LoadStreamStatus() error = %v", err)
			}
			if len(status.Quarantines) != 1 {
				t.Fatalf("quarantines = %#v, want one", status.Quarantines)
			}
		})
	}
}

func TestAdvanceAfterBatchSanitizesAndPersistsQuarantineDiagnostics(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "message body: hello raw-device-token bearer abc.def PAIR-123456 secret-pairing-code",
		}},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}

	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if len(status.Quarantines) != 1 {
		t.Fatalf("quarantines = %#v, want one", status.Quarantines)
	}
	for _, surface := range append(status.Diagnostics, status.Quarantines[0].Diagnostics) {
		assertNoForbiddenTestDiagnostics(t, surface)
		if !strings.Contains(surface, "[redacted]") {
			t.Fatalf("diagnostic %q does not contain redaction marker", surface)
		}
	}
}

func TestAdvanceAfterBatchRollsBackCursorAndQuarantineOnPersistenceFailure(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	if err := store.InjectAtomicWriteFailure(ctx, stream); err != nil {
		t.Fatalf("InjectAtomicWriteFailure() error = %v", err)
	}

	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 reason=missing_recipient",
		}},
	})
	if err == nil {
		t.Fatalf("AdvanceAfterBatch() error = nil, want injected failure")
	}
	got, err := store.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertTestCursorEqual(t, got, previous)
	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if len(status.Quarantines) != 0 {
		t.Fatalf("quarantines = %#v, want none after rollback", status.Quarantines)
	}
}

func TestAdvanceAfterBatchDuplicateReplayAdvancesFromDurablePreviousCursor(t *testing.T) {
	ctx := context.Background()
	appDataDir := t.TempDir()
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	store := NewSQLiteStore(appDataDir)
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}

	result, err := restarted.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m101", Result: ItemResultDuplicate}, {SourceMessageID: "m110", Result: ItemResultDuplicate}},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want true")
	}
	got, err := restarted.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertTestCursorEqual(t, got, proposed)
}

func TestRecordRunMetadataPersistsSeparatelyFromCursorJSON(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	cursor := testIMessageCursor("chat:abc", "4000", "2026-06-01T12:00:00Z", "guid-4000")
	metadata := testRunMetadata("cloud failed bearer abc.def raw-device-token=token")
	if err := store.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	if err := store.RecordRunMetadata(ctx, stream, metadata); err != nil {
		t.Fatalf("RecordRunMetadata() error = %v", err)
	}

	gotCursor, err := store.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertTestCursorEqual(t, gotCursor, cursor)
	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	wantMetadata := metadata
	wantMetadata.LastError = "cloud failed [redacted] [redacted]"
	assertTestMetadataEqual(t, status.Metadata, wantMetadata)

	db, err := store.open(ctx)
	if err != nil {
		t.Fatalf("open() error = %v", err)
	}
	defer db.Close()
	var cursorJSON string
	if err := db.QueryRowContext(ctx, `
		SELECT cursor_json
		FROM watermark_cursors
		WHERE source_system = ? AND source_account = ? AND source_stream_id = ?
	`, stream.SourceSystem, stream.SourceAccount, stream.SourceStreamID).Scan(&cursorJSON); err != nil {
		t.Fatalf("query cursor JSON error = %v", err)
	}
	for _, forbidden := range []string{"CreatedCount", "LastStartedAt", "cloud failed", "bearer", "raw-device-token"} {
		if strings.Contains(cursorJSON, forbidden) {
			t.Fatalf("cursor JSON contains metadata surface %q: %s", forbidden, cursorJSON)
		}
	}
}

func TestLoadStreamStatusReturnsZeroMetadataWhenNoRunMetadataRecorded(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	cursor := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	if err := store.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	if !status.Metadata.IsZero() {
		t.Fatalf("metadata = %#v, want zero metadata", status.Metadata)
	}
	if len(status.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %#v, want none", status.Diagnostics)
	}

	if err := store.RecordRunMetadata(ctx, stream, SyncRunMetadata{}); err != nil {
		t.Fatalf("RecordRunMetadata(zero) error = %v", err)
	}
	status, err = store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after zero metadata error = %v", err)
	}
	if !status.Metadata.IsZero() {
		t.Fatalf("metadata after zero record = %#v, want zero metadata", status.Metadata)
	}
}

func TestRecordRunMetadataPersistsCountsTimestampsAndSanitizedDiagnostics(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:sent"}
	metadata := testRunMetadata("message body: secret payload bearer abc.def PAIR-123456 secret-pairing-code=999")

	if err := store.RecordRunMetadata(ctx, stream, metadata); err != nil {
		t.Fatalf("RecordRunMetadata() error = %v", err)
	}

	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	want := metadata
	want.LastError = "[redacted]"
	assertTestMetadataEqual(t, status.Metadata, want)
	if len(status.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want last error diagnostic", status.Diagnostics)
	}
	for _, surface := range append(status.Diagnostics, status.Metadata.LastError) {
		assertNoForbiddenTestDiagnostics(t, surface)
	}
}

func TestAdvanceAfterBatchPersistsCursorQuarantineAndMetadataInOneTransaction(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	metadata := testRunMetadata("cloud validation failed bearer abc.def")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	result, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 bearer abc.def",
		}},
		Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want true")
	}

	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	assertTestCursorEqual(t, *status.Cursor, proposed)
	if len(status.Quarantines) != 1 {
		t.Fatalf("quarantines = %#v, want one", status.Quarantines)
	}
	assertNoForbiddenTestDiagnostics(t, status.Quarantines[0].Diagnostics)
	wantMetadata := metadata
	wantMetadata.LastError = "cloud validation failed [redacted]"
	assertTestMetadataEqual(t, status.Metadata, wantMetadata)
}

func TestAdvanceAfterBatchRollsBackCursorQuarantineAndMetadataOnPersistenceFailure(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	metadata := testRunMetadata("cloud validation failed bearer abc.def")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	if err := store.InjectAtomicWriteFailure(ctx, stream); err != nil {
		t.Fatalf("InjectAtomicWriteFailure() error = %v", err)
	}

	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 reason=missing_recipient",
		}},
		Metadata: metadata,
	})
	if err == nil {
		t.Fatalf("AdvanceAfterBatch() error = nil, want injected failure")
	}

	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	assertTestCursorEqual(t, *status.Cursor, previous)
	if len(status.Quarantines) != 0 {
		t.Fatalf("quarantines = %#v, want none after rollback", status.Quarantines)
	}
	if !status.Metadata.IsZero() {
		t.Fatalf("metadata = %#v, want zero after rollback", status.Metadata)
	}
}

func TestStreamStatusMetadataAndQuarantinePersistAfterStoreRestart(t *testing.T) {
	ctx := context.Background()
	appDataDir := t.TempDir()
	store := NewSQLiteStore(appDataDir)
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	metadata := testRunMetadata("cloud validation failed bearer abc.def")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 reason=missing_recipient",
		}},
		Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}

	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	status, err := restarted.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after restart error = %v", err)
	}
	assertTestCursorEqual(t, *status.Cursor, proposed)
	if len(status.Quarantines) != 1 {
		t.Fatalf("quarantines after restart = %#v, want one", status.Quarantines)
	}
	wantMetadata := metadata
	wantMetadata.LastError = "cloud validation failed [redacted]"
	assertTestMetadataEqual(t, status.Metadata, wantMetadata)
}

func TestRestartReopensSameDataDirectoryAndPreservesFullStreamStatus(t *testing.T) {
	ctx := context.Background()
	appDataDir := t.TempDir()
	store := NewSQLiteStore(appDataDir)
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	metadata := testRunMetadata("cloud validation failed bearer abc.def raw-device-token=abc")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 bearer abc.def raw-device-token=token",
		}},
		Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}
	before, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() before restart error = %v", err)
	}

	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	if restarted.DataDirectory() != appDataDir {
		t.Fatalf("Restart().DataDirectory() = %q, want %q", restarted.DataDirectory(), appDataDir)
	}
	after, err := restarted.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after restart error = %v", err)
	}
	if after.Cursor == nil {
		t.Fatalf("cursor after restart = nil, want persisted cursor")
	}
	assertTestCursorEqual(t, *after.Cursor, *before.Cursor)
	assertTestQuarantinesEqual(t, after.Quarantines, before.Quarantines)
	assertTestMetadataEqual(t, after.Metadata, before.Metadata)
	assertTestDiagnosticsEqual(t, after.Diagnostics, before.Diagnostics)
	for _, surface := range append(after.Diagnostics, after.Metadata.LastError) {
		assertNoForbiddenTestDiagnostics(t, surface)
	}
}

func TestDuplicateReplayAfterRestartAdvancesAndSurvivesSecondReopen(t *testing.T) {
	ctx := context.Background()
	appDataDir := t.TempDir()
	store := NewSQLiteStore(appDataDir)
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}

	result, err := restarted.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m101", Result: ItemResultDuplicate}, {SourceMessageID: "m110", Result: ItemResultDuplicate}},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() duplicate replay error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want duplicate replay to advance")
	}
	reopenedAgain, err := restarted.Restart(ctx)
	if err != nil {
		t.Fatalf("second Restart() error = %v", err)
	}
	got, err := reopenedAgain.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() after second restart error = %v", err)
	}
	assertTestCursorEqual(t, got, proposed)
}

func TestDiagnosticsRemainRedactedAfterRestartAcrossStatusSurfaces(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	metadata := testRunMetadata("message body: private payload bearer abc.def PAIR-123456 secret-pairing-code=999")
	if err := store.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	_, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []ItemResult{{SourceMessageID: "m111", Result: ItemResultInvalid}},
		Quarantines: []QuarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "message body: private body raw-device-token=token bearer abc.def PAIR-123456",
		}},
		Metadata: metadata,
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}

	restarted, err := store.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	status, err := restarted.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after restart error = %v", err)
	}
	if len(status.Quarantines) != 1 {
		t.Fatalf("quarantines after restart = %#v, want one", status.Quarantines)
	}
	surfaces := append([]string{}, status.Diagnostics...)
	surfaces = append(surfaces, status.Quarantines[0].Diagnostics, status.Metadata.LastError)
	for _, surface := range surfaces {
		assertNoForbiddenTestDiagnostics(t, surface)
		if !strings.Contains(surface, "[redacted]") {
			t.Fatalf("diagnostic %q does not contain redaction marker", surface)
		}
	}
}

func TestAdvanceCompareAndSwapWritesProposedWhenExpectedMatchesCurrent(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	expected := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	if err := store.SaveCursor(ctx, stream, expected); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	result, err := store.AdvanceCompareAndSwap(ctx, stream, expected, proposed)
	if err != nil {
		t.Fatalf("AdvanceCompareAndSwap() error = %v", err)
	}
	if !result.Advanced || result.Conflict {
		t.Fatalf("AdvanceCompareAndSwap() result = %#v, want advanced without conflict", result)
	}
	assertTestCursorEqual(t, result.Cursor, proposed)
	got, err := store.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertTestCursorEqual(t, got, proposed)
}

func TestAdvanceCompareAndSwapStaleConflictPreservesCurrentCursor(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	expected := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	current := testMailCursor("mailbox:inbox", "120", "2026-06-01T10:10:00Z", "m120")
	proposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	if err := store.SaveCursor(ctx, stream, current); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}

	result, err := store.AdvanceCompareAndSwap(ctx, stream, expected, proposed)
	if !errors.Is(err, ErrStaleCursorConflict) {
		t.Fatalf("AdvanceCompareAndSwap() error = %v, want ErrStaleCursorConflict", err)
	}
	if result.Advanced || !result.Conflict {
		t.Fatalf("AdvanceCompareAndSwap() result = %#v, want conflict without advancement", result)
	}
	assertTestCursorEqual(t, result.Cursor, current)
	got, err := store.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertTestCursorEqual(t, got, current)
}

func TestAdvanceCompareAndSwapScopesByFullSourceStream(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	inbox := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	sent := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:sent"}
	inboxExpected := testMailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	inboxProposed := testMailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	sentCurrent := testMailCursor("mailbox:sent", "205", "2026-06-02T11:00:00Z", "m205")
	if err := store.SaveCursor(ctx, inbox, inboxExpected); err != nil {
		t.Fatalf("SaveCursor(inbox) error = %v", err)
	}
	if err := store.SaveCursor(ctx, sent, sentCurrent); err != nil {
		t.Fatalf("SaveCursor(sent) error = %v", err)
	}

	result, err := store.AdvanceCompareAndSwap(ctx, inbox, inboxExpected, inboxProposed)
	if err != nil {
		t.Fatalf("AdvanceCompareAndSwap(inbox) error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("AdvanceCompareAndSwap(inbox) Advanced = false, want true")
	}
	gotSent, err := store.LoadCursor(ctx, sent)
	if err != nil {
		t.Fatalf("LoadCursor(sent) error = %v", err)
	}
	assertTestCursorEqual(t, gotSent, sentCurrent)
}

func TestTryAcquireStreamLockRejectsSameStreamUntilReleased(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}

	lock, first, err := store.TryAcquireStreamLock(ctx, stream)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(first) error = %v", err)
	}
	if !first.Acquired || first.Delayed || first.Scanned || first.Uploaded {
		t.Fatalf("first lock outcome = %#v, want acquired only", first)
	}
	secondLock, second, err := store.TryAcquireStreamLock(ctx, stream)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(second) error = %v", err)
	}
	if secondLock != nil {
		t.Fatalf("second lock = %#v, want nil while stream is locked", secondLock)
	}
	if second.Acquired || !second.Delayed || second.Scanned || second.Uploaded {
		t.Fatalf("second lock outcome = %#v, want delayed without scan/upload", second)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	reacquired, third, err := store.TryAcquireStreamLock(ctx, stream)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(after release) error = %v", err)
	}
	defer reacquired.Release()
	if !third.Acquired || third.Delayed {
		t.Fatalf("third lock outcome = %#v, want acquired after release", third)
	}
}

func TestTryAcquireStreamLockAllowsDifferentStreams(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	inbox := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	sent := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:sent"}

	inboxLock, inboxOutcome, err := store.TryAcquireStreamLock(ctx, inbox)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(inbox) error = %v", err)
	}
	defer inboxLock.Release()
	sentLock, sentOutcome, err := store.TryAcquireStreamLock(ctx, sent)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(sent) error = %v", err)
	}
	defer sentLock.Release()
	if !inboxOutcome.Acquired || !sentOutcome.Acquired {
		t.Fatalf("lock outcomes = %#v and %#v, want both acquired for different streams", inboxOutcome, sentOutcome)
	}
}

func TestResetCursorClearsCursorAndPreservesQuarantineAndMetadata(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	seed := seedTestStreamState(t, ctx, store, stream, testMailCursor("mailbox:inbox", "500", "2026-06-01T10:00:00Z", "m500"))

	if err := store.ResetCursor(ctx, stream); err != nil {
		t.Fatalf("ResetCursor() error = %v", err)
	}
	if _, err := store.LoadCursor(ctx, stream); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("LoadCursor() after reset error = %v, want sql.ErrNoRows", err)
	}
	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after reset error = %v", err)
	}
	if status.Cursor != nil {
		t.Fatalf("cursor after reset = %#v, want nil", status.Cursor)
	}
	assertTestQuarantinesEqual(t, status.Quarantines, seed.Quarantines)
	assertTestMetadataEqual(t, status.Metadata, seed.Metadata)
}

func TestPurgeStreamRemovesCursorQuarantinesAndMetadata(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	stream := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	seedTestStreamState(t, ctx, store, stream, testIMessageCursor("chat:abc", "500", "2026-06-01T10:00:00Z", "guid-500"))

	if err := store.PurgeStream(ctx, stream); err != nil {
		t.Fatalf("PurgeStream() error = %v", err)
	}
	if _, err := store.LoadCursor(ctx, stream); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("LoadCursor() after purge error = %v, want sql.ErrNoRows", err)
	}
	status, err := store.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() after purge error = %v", err)
	}
	if status.Cursor != nil || len(status.Quarantines) != 0 || !status.Metadata.IsZero() {
		t.Fatalf("status after purge = %#v, want all selected stream records removed", status)
	}
}

func TestResetCursorPreservesNeighboringStreamsByFullSourceStream(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	target := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	sameAccountDifferentStream := SourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:sent"}
	differentAccount := SourceStream{SourceSystem: "apple_mail", SourceAccount: "personal@example.test", SourceStreamID: "mailbox:inbox"}
	targetSeed := seedTestStreamState(t, ctx, store, target, testMailCursor("mailbox:inbox", "500", "2026-06-01T10:00:00Z", "m500"))
	sameAccountSeed := seedTestStreamState(t, ctx, store, sameAccountDifferentStream, testMailCursor("mailbox:sent", "600", "2026-06-01T11:00:00Z", "m600"))
	differentAccountSeed := seedTestStreamState(t, ctx, store, differentAccount, testMailCursor("mailbox:inbox", "700", "2026-06-01T12:00:00Z", "m700"))

	if err := store.ResetCursor(ctx, target); err != nil {
		t.Fatalf("ResetCursor() error = %v", err)
	}
	targetStatus, err := store.LoadStreamStatus(ctx, target)
	if err != nil {
		t.Fatalf("LoadStreamStatus(target) error = %v", err)
	}
	if targetStatus.Cursor != nil {
		t.Fatalf("target cursor after reset = %#v, want nil", targetStatus.Cursor)
	}
	assertTestQuarantinesEqual(t, targetStatus.Quarantines, targetSeed.Quarantines)
	assertTestMetadataEqual(t, targetStatus.Metadata, targetSeed.Metadata)
	assertTestStreamState(t, ctx, store, sameAccountSeed)
	assertTestStreamState(t, ctx, store, differentAccountSeed)
}

func TestPurgeStreamPreservesNeighboringStreamsByFullSourceStream(t *testing.T) {
	ctx := context.Background()
	store := NewSQLiteStore(t.TempDir())
	target := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	sameAccountDifferentStream := SourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:def"}
	differentAccount := SourceStream{SourceSystem: "imessage", SourceAccount: "+15559876543", SourceStreamID: "chat:abc"}
	seedTestStreamState(t, ctx, store, target, testIMessageCursor("chat:abc", "500", "2026-06-01T10:00:00Z", "guid-500"))
	sameAccountSeed := seedTestStreamState(t, ctx, store, sameAccountDifferentStream, testIMessageCursor("chat:def", "600", "2026-06-01T11:00:00Z", "guid-600"))
	differentAccountSeed := seedTestStreamState(t, ctx, store, differentAccount, testIMessageCursor("chat:abc", "700", "2026-06-01T12:00:00Z", "guid-700"))

	if err := store.PurgeStream(ctx, target); err != nil {
		t.Fatalf("PurgeStream() error = %v", err)
	}
	targetStatus, err := store.LoadStreamStatus(ctx, target)
	if err != nil {
		t.Fatalf("LoadStreamStatus(target) error = %v", err)
	}
	if targetStatus.Cursor != nil || len(targetStatus.Quarantines) != 0 || !targetStatus.Metadata.IsZero() {
		t.Fatalf("target status after purge = %#v, want empty", targetStatus)
	}
	assertTestStreamState(t, ctx, store, sameAccountSeed)
	assertTestStreamState(t, ctx, store, differentAccountSeed)
}

func TestDebugResetAndPurgeRemainInternalRepositoryMaintenanceMethods(t *testing.T) {
	type developerMaintenanceStore interface {
		ResetCursor(context.Context, SourceStream) error
		PurgeStream(context.Context, SourceStream) error
	}
	var _ developerMaintenanceStore = NewSQLiteStore(t.TempDir())
	var _ Store = NewSQLiteStore(t.TempDir())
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

type testSeededStreamState struct {
	Stream      SourceStream
	Cursor      CursorEnvelope
	Quarantines []QuarantineRecord
	Metadata    SyncRunMetadata
}

func seedTestStreamState(t *testing.T, ctx context.Context, store Store, stream SourceStream, cursor CursorEnvelope) testSeededStreamState {
	t.Helper()
	quarantines := []QuarantineRecord{{
		SourceMessageID:   "invalid-" + stream.SourceAccount + "-" + stream.SourceStreamID,
		SourceIdentity:    stream.SourceSystem + ":" + stream.SourceAccount + ":" + stream.SourceStreamID,
		ValidationDetails: "invalid",
		Diagnostics:       "sanitized invalid message",
	}}
	metadata := testRunMetadata("cloud validation failed bearer abc.def")
	metadata.LastError = "cloud validation failed [redacted]"
	if err := store.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor(seed) error = %v", err)
	}
	result, err := store.AdvanceAfterBatch(ctx, BatchAdvance{
		Stream:         stream,
		ExpectedCursor: cursor,
		ProposedCursor: cursor,
		ItemResults:    []ItemResult{{SourceMessageID: quarantines[0].SourceMessageID, Result: ItemResultInvalid}},
		Quarantines:    quarantines,
		Metadata:       testRunMetadata("cloud validation failed bearer abc.def"),
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch(seed) error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("AdvanceAfterBatch(seed) Advanced = false, want true")
	}
	return testSeededStreamState{Stream: stream, Cursor: cursor, Quarantines: quarantines, Metadata: metadata}
}

func assertTestStreamState(t *testing.T, ctx context.Context, store Store, want testSeededStreamState) {
	t.Helper()
	got, err := store.LoadStreamStatus(ctx, want.Stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus(%#v) error = %v", want.Stream, err)
	}
	if got.Cursor == nil {
		t.Fatalf("cursor for %#v = nil, want %#v", want.Stream, want.Cursor)
	}
	assertTestCursorEqual(t, *got.Cursor, want.Cursor)
	assertTestQuarantinesEqual(t, got.Quarantines, want.Quarantines)
	assertTestMetadataEqual(t, got.Metadata, want.Metadata)
}

func assertTestQuarantinesEqual(t *testing.T, got, want []QuarantineRecord) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("quarantines = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("quarantine[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func assertTestDiagnosticsEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("diagnostics = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("diagnostic[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func assertNoForbiddenTestDiagnostics(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{"raw-device-token", "bearer ", "PAIR-", "message body:", "secret-pairing-code"} {
		if strings.Contains(strings.ToLower(surface), strings.ToLower(forbidden)) {
			t.Fatalf("diagnostic surface leaked %q: %q", forbidden, surface)
		}
	}
}

func testRunMetadata(lastError string) SyncRunMetadata {
	return SyncRunMetadata{
		LastStartedAt:    time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		LastFinishedAt:   time.Date(2026, 6, 1, 12, 1, 0, 0, time.UTC),
		LastSuccessfulAt: time.Date(2026, 6, 1, 12, 1, 0, 0, time.UTC),
		CreatedCount:     3,
		DuplicateCount:   2,
		InvalidCount:     1,
		QuarantinedCount: 1,
		ErrorCount:       1,
		LastError:        lastError,
	}
}

func assertTestMetadataEqual(t *testing.T, got, want SyncRunMetadata) {
	t.Helper()
	if got != want {
		t.Fatalf("metadata = %#v, want %#v", got, want)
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
