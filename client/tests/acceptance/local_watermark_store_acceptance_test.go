package acceptance

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/watermark"
)

const pendingLocalWatermarkStore = "pending: Local Watermark Store not yet implemented"

func TestAC1EmptyStreamInitializationReturnsReaderInitialCursor(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	initial := mailCursor("mailbox:inbox", "0", "1970-01-01T00:00:00Z", "0")

	got, err := harness.InitialCursor(ctx, stream, initial)
	if err != nil {
		t.Fatalf("InitialCursor() error = %v", err)
	}
	assertCursorEqual(t, got, initial)
}

func TestAC2PerStreamCursorPersistenceIsKeyedIndependently(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	streams := []struct {
		stream sourceStream
		cursor cursorEnvelope
	}{
		{sourceStream{"apple_mail", "work@example.test", "mailbox:inbox"}, mailCursor("mailbox:inbox", "101", "2026-06-01T10:00:00Z", "m101")},
		{sourceStream{"apple_mail", "work@example.test", "mailbox:sent"}, mailCursor("mailbox:sent", "205", "2026-06-02T11:00:00Z", "m205")},
		{sourceStream{"imessage", "+15551234567", "chat:customer-a"}, imessageCursor("chat:customer-a", "3009", "2026-06-03T12:00:00Z", "guid-3009")},
	}

	for _, item := range streams {
		if err := harness.SaveCursor(ctx, item.stream, item.cursor); err != nil {
			t.Fatalf("SaveCursor(%#v) error = %v", item.stream, err)
		}
	}
	for _, item := range streams {
		got, err := harness.LoadCursor(ctx, item.stream)
		if err != nil {
			t.Fatalf("LoadCursor(%#v) error = %v", item.stream, err)
		}
		assertCursorEqual(t, got, item.cursor)
	}
}

func TestAC3VersionedCursorValidationRejectsInvalidCursorsRecoverably(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	if err := harness.SaveCursor(ctx, stream, previous); err != nil {
		t.Fatalf("SaveCursor(previous) error = %v", err)
	}

	tests := []struct {
		name   string
		cursor cursorEnvelope
	}{
		{name: "missing version", cursor: cursorEnvelope{SourceSystem: "apple_mail", Values: map[string]string{"mailbox_id": "mailbox:inbox"}}},
		{name: "wrong source system", cursor: cursorEnvelope{Version: 1, SourceSystem: "imessage", Values: map[string]string{"mailbox_id": "mailbox:inbox"}}},
		{name: "malformed json", cursor: cursorEnvelope{Version: 1, SourceSystem: "apple_mail", Malformed: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := harness.SaveCursor(ctx, stream, tt.cursor)
			if !isRecoverableLocalStateError(err) {
				t.Fatalf("SaveCursor() error = %v, want recoverable local state error", err)
			}
			got, loadErr := harness.LoadCursor(ctx, stream)
			if loadErr != nil {
				t.Fatalf("LoadCursor() error = %v", loadErr)
			}
			assertCursorEqual(t, got, previous)
		})
	}
}

func TestAC4AppleMailCursorRequiresStableCompoundFields(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:archive"}
	cursor := mailCursor("mailbox:archive", "880", "2026-06-04T08:00:00Z", "message-id-880")

	if err := harness.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	got, err := harness.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertCursorHasFields(t, got, "mailbox_id", "highest_rowid", "last_source_timestamp", "tie_breaker_message_id")

	for _, missing := range []string{"mailbox_id", "highest_rowid", "last_source_timestamp", "tie_breaker_message_id"} {
		t.Run("missing "+missing, func(t *testing.T) {
			bad := cloneCursor(cursor)
			delete(bad.Values, missing)
			if err := harness.SaveCursor(ctx, stream, bad); !isRecoverableLocalStateError(err) {
				t.Fatalf("SaveCursor() error = %v, want recoverable local state error", err)
			}
		})
	}
}

func TestAC5IMessageCursorRequiresChatRowTimestampAndGuidFields(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	cursor := imessageCursor("chat:abc", "4221", "2026-06-04T09:00:00Z", "guid-4221")

	if err := harness.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
	got, err := harness.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() error = %v", err)
	}
	assertCursorHasFields(t, got, "stream_identity", "highest_message_rowid", "last_source_timestamp", "source_guid")

	for _, missing := range []string{"stream_identity", "highest_message_rowid", "last_source_timestamp"} {
		t.Run("missing "+missing, func(t *testing.T) {
			bad := cloneCursor(cursor)
			delete(bad.Values, missing)
			if err := harness.SaveCursor(ctx, stream, bad); !isRecoverableLocalStateError(err) {
				t.Fatalf("SaveCursor() error = %v, want recoverable local state error", err)
			}
		})
	}
}

func TestAC6AdvanceAfterCreatedAndDuplicateResults(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := mailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	mustSaveCursor(t, ctx, harness, stream, previous)

	result, err := harness.AdvanceAfterBatch(ctx, batchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults: []itemResult{
			{SourceMessageID: "m101", Result: "created"},
			{SourceMessageID: "m102", Result: "duplicate"},
			{SourceMessageID: "m110", Result: "created"},
		},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want true")
	}
	assertCursorEqual(t, result.Cursor, proposed)
}

func TestAC7UnsafeBatchResultsDoNotAdvanceCursor(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	tests := []struct {
		name    string
		attempt batchAdvance
	}{
		{name: "item error", attempt: batchAdvance{ItemResults: []itemResult{{SourceMessageID: "m101", Result: "created"}, {SourceMessageID: "m102", Result: "error"}}}},
		{name: "request failure", attempt: batchAdvance{RequestErr: errors.New("request failed")}},
		{name: "timeout", attempt: batchAdvance{TimedOut: true}},
		{name: "unknown result", attempt: batchAdvance{ItemResults: []itemResult{{SourceMessageID: "m101", Result: "unknown"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			harness := newLocalWatermarkStoreHarness(t)
			stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
			previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
			proposed := mailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
			mustSaveCursor(t, ctx, harness, stream, previous)
			tt.attempt.Stream = stream
			tt.attempt.ExpectedCursor = previous
			tt.attempt.ProposedCursor = proposed

			result, _ := harness.AdvanceAfterBatch(ctx, tt.attempt)
			if result.Advanced {
				t.Fatalf("Advanced = true, want false")
			}
			got, err := harness.LoadCursor(ctx, stream)
			if err != nil {
				t.Fatalf("LoadCursor() error = %v", err)
			}
			assertCursorEqual(t, got, previous)
		})
	}
}

func TestAC8QuarantineInvalidItemAllowsCursorAdvanceWithSanitizedDiagnostics(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := mailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	mustSaveCursor(t, ctx, harness, stream, previous)

	result, err := harness.AdvanceAfterBatch(ctx, batchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults: []itemResult{
			{SourceMessageID: "m101", Result: "created"},
			{SourceMessageID: "m111", Result: "invalid"},
		},
		Quarantines: []quarantineRecord{{
			SourceMessageID:   "m111",
			SourceIdentity:    "apple_mail:work@example.test:mailbox:inbox:m111",
			ValidationDetails: "missing recipient",
			Diagnostics:       "rowid=111 reason=missing_recipient",
		}},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want true after quarantine")
	}
	status := mustLoadStreamStatus(t, ctx, harness, stream)
	if len(status.Quarantines) != 1 {
		t.Fatalf("quarantines = %#v, want one record", status.Quarantines)
	}
	assertNoForbiddenDiagnostics(t, status.Quarantines[0].Diagnostics)
}

func TestAC9RestartAfterCloudSuccessBeforeLocalSaveResendsAndAdvancesOnDuplicates(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := mailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	mustSaveCursor(t, ctx, harness, stream, previous)

	restarted, err := harness.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	got, err := restarted.LoadCursor(ctx, stream)
	if err != nil {
		t.Fatalf("LoadCursor() after restart error = %v", err)
	}
	assertCursorEqual(t, got, previous)

	result, err := restarted.AdvanceAfterBatch(ctx, batchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []itemResult{{SourceMessageID: "m101", Result: "duplicate"}, {SourceMessageID: "m110", Result: "duplicate"}},
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch() duplicate replay error = %v", err)
	}
	if !result.Advanced {
		t.Fatalf("Advanced = false, want duplicate replay to advance")
	}
}

func TestAC10SyncMetadataPersistsSeparatelyFromCursorJSON(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	cursor := imessageCursor("chat:abc", "4000", "2026-06-01T12:00:00Z", "guid-4000")
	metadata := syncRunMetadata{
		LastStartedAt:    time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		LastFinishedAt:   time.Date(2026, 6, 1, 12, 1, 0, 0, time.UTC),
		LastSuccessfulAt: time.Date(2026, 6, 1, 12, 1, 0, 0, time.UTC),
		CreatedCount:     3,
		DuplicateCount:   2,
		InvalidCount:     1,
		QuarantinedCount: 1,
		ErrorCount:       0,
		LastError:        "",
	}
	mustSaveCursor(t, ctx, harness, stream, cursor)
	if err := harness.RecordRunMetadata(ctx, stream, metadata); err != nil {
		t.Fatalf("RecordRunMetadata() error = %v", err)
	}

	status := mustLoadStreamStatus(t, ctx, harness, stream)
	assertCursorEqual(t, *status.Cursor, cursor)
	assertMetadataEqual(t, status.Metadata, metadata)
}

func TestAC11PerStreamLockRejectsOrDelaysOverlappingRuns(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}

	lock, first, err := harness.TryAcquireStreamLock(ctx, stream)
	if err != nil {
		t.Fatalf("TryAcquireStreamLock(first) error = %v", err)
	}
	defer lock.Release()
	if !first.Acquired {
		t.Fatalf("first lock Acquired = false, want true")
	}
	_, second, err := harness.TryAcquireStreamLock(ctx, stream)
	if err == nil && second.Acquired {
		t.Fatalf("second lock acquired while first run is active")
	}
	if second.Scanned || second.Uploaded {
		t.Fatalf("second run scanned/uploaded while lock unavailable: %#v", second)
	}
	if err == nil && !second.Delayed {
		t.Fatalf("second lock outcome = %#v, want rejected error or delayed", second)
	}
}

func TestAC12CompareAndSwapAdvancesOnlyFromExpectedCursor(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	cursorA := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	cursorB := mailCursor("mailbox:inbox", "110", "2026-06-01T10:05:00Z", "m110")
	cursorC := mailCursor("mailbox:inbox", "120", "2026-06-01T10:10:00Z", "m120")
	mustSaveCursor(t, ctx, harness, stream, cursorA)

	first, err := harness.AdvanceCompareAndSwap(ctx, stream, cursorA, cursorC)
	if err != nil || !first.Advanced {
		t.Fatalf("AdvanceCompareAndSwap(A,C) = %#v, %v; want advance", first, err)
	}
	stale, err := harness.AdvanceCompareAndSwap(ctx, stream, cursorA, cursorB)
	if err == nil && !stale.Conflict {
		t.Fatalf("stale AdvanceCompareAndSwap(A,B) = %#v, nil; want stale conflict", stale)
	}
	got, loadErr := harness.LoadCursor(ctx, stream)
	if loadErr != nil {
		t.Fatalf("LoadCursor() error = %v", loadErr)
	}
	assertCursorEqual(t, got, cursorC)
}

func TestAC13DebugResetClearsCursorAndPreservesQuarantineAndHistory(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	seedStreamState(t, ctx, harness, stream)

	if err := harness.ResetCursor(ctx, stream); err != nil {
		t.Fatalf("ResetCursor() error = %v", err)
	}
	status := mustLoadStreamStatus(t, ctx, harness, stream)
	if status.Cursor != nil {
		t.Fatalf("cursor after reset = %#v, want nil", status.Cursor)
	}
	if len(status.Quarantines) == 0 {
		t.Fatalf("quarantines were not preserved")
	}
	if status.Metadata.LastStartedAt.IsZero() {
		t.Fatalf("run metadata was not preserved")
	}
}

func TestAC14DebugFullPurgeRemovesStreamCursorQuarantinesAndMetadata(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "imessage", SourceAccount: "+15551234567", SourceStreamID: "chat:abc"}
	seedStreamState(t, ctx, harness, stream)

	if err := harness.PurgeStream(ctx, stream); err != nil {
		t.Fatalf("PurgeStream() error = %v", err)
	}
	status := mustLoadStreamStatus(t, ctx, harness, stream)
	if status.Cursor != nil || len(status.Quarantines) != 0 || !status.Metadata.IsZero() {
		t.Fatalf("status after purge = %#v, want all stream records removed", status)
	}
}

func TestAC15DurabilitySurvivesProcessRestartFromAppDataDirectory(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	seedStreamState(t, ctx, harness, stream)
	before := mustLoadStreamStatus(t, ctx, harness, stream)

	restarted, err := harness.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	after := mustLoadStreamStatus(t, ctx, restarted, stream)
	if harness.DataDirectory() == "" {
		t.Fatalf("DataDirectory() = empty, want local app data path")
	}
	assertCursorEqual(t, *after.Cursor, *before.Cursor)
	if len(after.Quarantines) != len(before.Quarantines) {
		t.Fatalf("quarantine count after restart = %d, want %d", len(after.Quarantines), len(before.Quarantines))
	}
	assertMetadataEqual(t, after.Metadata, before.Metadata)
}

func TestAC16BatchStateWritesAreAtomicAcrossCursorQuarantineAndMetadata(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	previous := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	proposed := mailCursor("mailbox:inbox", "111", "2026-06-01T10:06:00Z", "m111")
	mustSaveCursor(t, ctx, harness, stream, previous)
	if err := harness.InjectAtomicWriteFailure(ctx, stream); err != nil {
		t.Fatalf("InjectAtomicWriteFailure() error = %v", err)
	}

	_, err := harness.AdvanceAfterBatch(ctx, batchAdvance{
		Stream:         stream,
		ExpectedCursor: previous,
		ProposedCursor: proposed,
		ItemResults:    []itemResult{{SourceMessageID: "m111", Result: "invalid"}},
		Quarantines:    []quarantineRecord{{SourceMessageID: "m111", SourceIdentity: "m111", ValidationDetails: "invalid"}},
		Metadata:       syncRunMetadata{InvalidCount: 1, QuarantinedCount: 1},
	})
	if err == nil {
		t.Fatalf("AdvanceAfterBatch() error = nil, want injected write failure")
	}
	status := mustLoadStreamStatus(t, ctx, harness, stream)
	assertCursorEqual(t, *status.Cursor, previous)
	if len(status.Quarantines) != 0 || status.Metadata.QuarantinedCount != 0 {
		t.Fatalf("partial batch state persisted after failure: %#v", status)
	}
}

func TestAC17ObservabilityDiagnosticsSurviveRestartAndRedactSensitiveContent(t *testing.T) {
	requireLocalWatermarkStoreScaffoldAcceptance(t)

	ctx := context.Background()
	harness := newLocalWatermarkStoreHarness(t)
	stream := sourceStream{SourceSystem: "apple_mail", SourceAccount: "work@example.test", SourceStreamID: "mailbox:inbox"}
	cursor := mailCursor("mailbox:inbox", "100", "2026-06-01T10:00:00Z", "m100")
	mustSaveCursor(t, ctx, harness, stream, cursor)
	if err := harness.RecordRunMetadata(ctx, stream, syncRunMetadata{
		LastStartedAt:  time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		LastFinishedAt: time.Date(2026, 6, 1, 10, 1, 0, 0, time.UTC),
		ErrorCount:     1,
		LastError:      "sanitized cloud timeout",
	}); err != nil {
		t.Fatalf("RecordRunMetadata() error = %v", err)
	}

	restarted, err := harness.Restart(ctx)
	if err != nil {
		t.Fatalf("Restart() error = %v", err)
	}
	status := mustLoadStreamStatus(t, ctx, restarted, stream)
	for _, surface := range append(status.Diagnostics, status.Metadata.LastError) {
		assertNoForbiddenDiagnostics(t, surface)
	}
}

type localWatermarkStoreHarness = watermark.Store
type sourceStream = watermark.SourceStream
type cursorEnvelope = watermark.CursorEnvelope
type batchAdvance = watermark.BatchAdvance
type itemResult = watermark.ItemResult
type advanceResult = watermark.AdvanceResult
type quarantineRecord = watermark.QuarantineRecord
type syncRunMetadata = watermark.SyncRunMetadata
type streamStatus = watermark.StreamStatus
type streamLock = watermark.StreamLock
type lockOutcome = watermark.LockOutcome

func newLocalWatermarkStoreHarness(t *testing.T) localWatermarkStoreHarness {
	t.Helper()
	return watermark.NewSQLiteStore(t.TempDir())
}

func requireLocalWatermarkStoreScaffoldAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("LOCAL_WATERMARK_STORE_ACCEPTANCE") != "1" {
		t.Skip(pendingLocalWatermarkStore)
	}
}

func mailCursor(mailboxID, highestRowID, lastTimestamp, tieBreakerMessageID string) cursorEnvelope {
	return cursorEnvelope{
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

func imessageCursor(streamIdentity, highestRowID, lastTimestamp, sourceGUID string) cursorEnvelope {
	return cursorEnvelope{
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

func mustSaveCursor(t *testing.T, ctx context.Context, harness localWatermarkStoreHarness, stream sourceStream, cursor cursorEnvelope) {
	t.Helper()
	if err := harness.SaveCursor(ctx, stream, cursor); err != nil {
		t.Fatalf("SaveCursor() error = %v", err)
	}
}

func mustLoadStreamStatus(t *testing.T, ctx context.Context, harness localWatermarkStoreHarness, stream sourceStream) streamStatus {
	t.Helper()
	status, err := harness.LoadStreamStatus(ctx, stream)
	if err != nil {
		t.Fatalf("LoadStreamStatus() error = %v", err)
	}
	return status
}

func seedStreamState(t *testing.T, ctx context.Context, harness localWatermarkStoreHarness, stream sourceStream) {
	t.Helper()
	cursor := cursorEnvelope{Version: 1, SourceSystem: stream.SourceSystem, Values: map[string]string{
		"stream_identity":       stream.SourceStreamID,
		"highest_message_rowid": "500",
		"last_source_timestamp": "2026-06-01T10:00:00Z",
		"source_guid":           "guid-500",
	}}
	if stream.SourceSystem == "apple_mail" {
		cursor = mailCursor(stream.SourceStreamID, "500", "2026-06-01T10:00:00Z", "m500")
	}
	metadata := syncRunMetadata{
		LastStartedAt:    time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		LastFinishedAt:   time.Date(2026, 6, 1, 10, 1, 0, 0, time.UTC),
		LastSuccessfulAt: time.Date(2026, 6, 1, 10, 1, 0, 0, time.UTC),
		CreatedCount:     2,
		QuarantinedCount: 1,
	}
	mustSaveCursor(t, ctx, harness, stream, cursor)
	_, err := harness.AdvanceAfterBatch(ctx, batchAdvance{
		Stream:         stream,
		ExpectedCursor: cursor,
		ProposedCursor: cursor,
		ItemResults:    []itemResult{{SourceMessageID: "invalid-1", Result: "invalid"}},
		Quarantines:    []quarantineRecord{{SourceMessageID: "invalid-1", SourceIdentity: "invalid-1", ValidationDetails: "invalid", Diagnostics: "sanitized invalid message"}},
		Metadata:       metadata,
	})
	if err != nil {
		t.Fatalf("AdvanceAfterBatch(seed) error = %v", err)
	}
}

func assertCursorEqual(t *testing.T, got, want cursorEnvelope) {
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

func assertCursorHasFields(t *testing.T, cursor cursorEnvelope, fields ...string) {
	t.Helper()
	for _, field := range fields {
		if cursor.Values[field] == "" {
			t.Fatalf("cursor missing field %q: %#v", field, cursor)
		}
	}
}

func assertMetadataEqual(t *testing.T, got, want syncRunMetadata) {
	t.Helper()
	if got != want {
		t.Fatalf("metadata = %#v, want %#v", got, want)
	}
}

func assertNoForbiddenDiagnostics(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{"raw-device-token", "bearer ", "PAIR-", "message body:", "secret-pairing-code"} {
		if strings.Contains(strings.ToLower(surface), strings.ToLower(forbidden)) {
			t.Fatalf("diagnostic surface leaked %q: %q", forbidden, surface)
		}
	}
}

func cloneCursor(cursor cursorEnvelope) cursorEnvelope {
	cloned := cursorEnvelope{
		Version:      cursor.Version,
		SourceSystem: cursor.SourceSystem,
		Values:       map[string]string{},
		Malformed:    cursor.Malformed,
	}
	for key, value := range cursor.Values {
		cloned.Values[key] = value
	}
	return cloned
}

func isRecoverableLocalStateError(err error) bool {
	return err != nil && (errors.Is(err, errRecoverableLocalState) || strings.Contains(strings.ToLower(err.Error()), "recoverable"))
}

var errRecoverableLocalState = watermark.ErrRecoverableLocalState
