package cloudsync

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/watermark"
)

func TestRunAdvancesDurableWatermarkForCreatedAndDuplicateBatch(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	client := NewClient(Config{WatermarkStore: store})
	messages := testCloudSyncMessages(2)
	messages[0].LocalMessage.SourceMailbox = "mailbox:inbox"

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		InitialCursor: testCursor("cursor-000"),
		Messages:      messages,
		ResponseScript: []ScriptedBatchResponse{{
			StatusCode: http.StatusOK,
			Results: []ItemResult{
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusDuplicate},
			},
		}},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(store.advances) != 1 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want 1", len(store.advances))
	}
	advance := store.advances[0]
	if advance.Stream != testCloudSyncStream() {
		t.Fatalf("Stream = %#v, want source stream from run request", advance.Stream)
	}
	if !reflect.DeepEqual(advance.ExpectedCursor, testCursor("cursor-000")) {
		t.Fatalf("ExpectedCursor = %#v, want initial cursor", advance.ExpectedCursor)
	}
	if !reflect.DeepEqual(advance.ProposedCursor, testCursor("cursor-002")) {
		t.Fatalf("ProposedCursor = %#v, want last message cursor", advance.ProposedCursor)
	}
	wantResults := []watermark.ItemResult{
		{SourceMessageID: "source-001", Result: watermark.ItemResultCreated},
		{SourceMessageID: "source-002", Result: watermark.ItemResultDuplicate},
	}
	if !reflect.DeepEqual(advance.ItemResults, wantResults) {
		t.Fatalf("ItemResults = %#v, want %#v", advance.ItemResults, wantResults)
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-002")) {
		t.Fatalf("Watermark = %#v, want durable advanced cursor", result.Watermark)
	}
}

func TestRunAdvancesAfterInvalidItemIsDurablyQuarantined(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	client := NewClient(Config{WatermarkStore: store})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(2),
		ResponseScript: []ScriptedBatchResponse{{
			StatusCode: http.StatusOK,
			Results: []ItemResult{
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusInvalid, Diagnostics: "Authorization: Bearer secret-token; /Users/daniel/private/Mail/message.emlx"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(store.advances) != 1 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want 1", len(store.advances))
	}
	if len(store.advances[0].Quarantines) != 1 {
		t.Fatalf("Quarantines = %#v, want one durable quarantine", store.advances[0].Quarantines)
	}
	assertCloudSyncDiagnosticRedacted(t, store.advances[0].Quarantines[0].Diagnostics)
	if result.Progress.Quarantined != 1 || len(result.Quarantines) != 1 {
		t.Fatalf("quarantine progress/result = %#v/%#v, want persisted quarantine counted", result.Progress, result.Quarantines)
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-002")) {
		t.Fatalf("Watermark = %#v, want advanced after durable quarantine", result.Watermark)
	}
}

func TestRunDoesNotAdvanceWhenInvalidQuarantinePersistenceFails(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	store.advanceErr = errors.New("quarantine write failed")
	client := NewClient(Config{WatermarkStore: store})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(1),
		ResponseScript: []ScriptedBatchResponse{{
			StatusCode: http.StatusOK,
			Results: []ItemResult{{
				ClientMessageID: "client-001",
				SourceMessageID: "source-001",
				Status:          api.UploadStatusInvalid,
				Diagnostics:     "body_text too large",
			}},
		}},
	})
	if err == nil {
		t.Fatal("Run() error = nil, want durable quarantine failure")
	}
	if len(store.advances) != 1 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want attempted durable quarantine", len(store.advances))
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-000")) {
		t.Fatalf("Watermark = %#v, want unchanged initial cursor", result.Watermark)
	}
	if result.Progress.Quarantined != 0 {
		t.Fatalf("Quarantined = %d, want 0 without durable quarantine", result.Progress.Quarantined)
	}
	if !reflect.DeepEqual(result.PendingSourceMessageIDs, []string{"source-001"}) {
		t.Fatalf("PendingSourceMessageIDs = %#v, want attempted range", result.PendingSourceMessageIDs)
	}
}

func TestRunDoesNotAdvanceUnsafeItemAndReportsFullAttemptedRangePending(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	client := NewClient(Config{WatermarkStore: store})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(2),
		ResponseScript: []ScriptedBatchResponse{{
			StatusCode: http.StatusOK,
			Results: []ItemResult{
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusError, Diagnostics: "temporary persistence failure"},
			},
		}},
	})
	if err == nil {
		t.Fatal("Run() error = nil, want unsafe item failure")
	}
	if len(store.advances) != 0 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want none for verifier-unsafe batch", len(store.advances))
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-000")) {
		t.Fatalf("Watermark = %#v, want unchanged initial cursor", result.Watermark)
	}
	wantPending := []string{"source-001", "source-002"}
	if !reflect.DeepEqual(result.PendingSourceMessageIDs, wantPending) {
		t.Fatalf("PendingSourceMessageIDs = %#v, want %#v", result.PendingSourceMessageIDs, wantPending)
	}
}

func TestRunDoesNotAdvanceMalformedSuccessResponse(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	client := NewClient(Config{WatermarkStore: store})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(1),
		ResponseScript: []ScriptedBatchResponse{{
			StatusCode: http.StatusOK,
			Body:       `{"results":[`,
		}},
	})
	if err == nil {
		t.Fatal("Run() error = nil, want malformed success failure")
	}
	if len(store.advances) != 0 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want none for malformed success", len(store.advances))
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-000")) {
		t.Fatalf("Watermark = %#v, want unchanged initial cursor", result.Watermark)
	}
}

func TestRunKeepsBatchOneDurableAdvancementWhenBatchTwoExhaustsRetries(t *testing.T) {
	store := newFakeWatermarkStore(testCursor("cursor-000"))
	client := NewClient(Config{BatchSize: 2, WatermarkStore: store})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "device-token",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(3),
		ResponseScript: []ScriptedBatchResponse{
			{
				StatusCode: http.StatusOK,
				Results: []ItemResult{
					{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
					{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusCreated},
				},
			},
			{StatusCode: http.StatusInternalServerError},
			{StatusCode: http.StatusInternalServerError},
			{StatusCode: http.StatusInternalServerError},
		},
	})
	if err == nil {
		t.Fatal("Run() error = nil, want second batch retry exhaustion")
	}
	if len(store.advances) != 1 {
		t.Fatalf("AdvanceAfterBatch calls = %d, want first batch only", len(store.advances))
	}
	if !reflect.DeepEqual(result.Watermark, testCursor("cursor-002")) {
		t.Fatalf("Watermark = %#v, want durable cursor from first batch", result.Watermark)
	}
	if !reflect.DeepEqual(result.PendingSourceMessageIDs, []string{"source-003"}) {
		t.Fatalf("PendingSourceMessageIDs = %#v, want failed second batch range", result.PendingSourceMessageIDs)
	}
}

type fakeWatermarkStore struct {
	cursor     watermark.CursorEnvelope
	advances   []watermark.BatchAdvance
	advanceErr error
}

func newFakeWatermarkStore(cursor watermark.CursorEnvelope) *fakeWatermarkStore {
	return &fakeWatermarkStore{cursor: cursor}
}

func (s *fakeWatermarkStore) InitialCursor(context.Context, watermark.SourceStream, watermark.CursorEnvelope) (watermark.CursorEnvelope, error) {
	return s.cursor, nil
}

func (s *fakeWatermarkStore) SaveCursor(_ context.Context, _ watermark.SourceStream, cursor watermark.CursorEnvelope) error {
	s.cursor = cursor
	return nil
}

func (s *fakeWatermarkStore) LoadCursor(context.Context, watermark.SourceStream) (watermark.CursorEnvelope, error) {
	if s.cursor.Version == 0 {
		return watermark.CursorEnvelope{}, sql.ErrNoRows
	}
	return s.cursor, nil
}

func (s *fakeWatermarkStore) AdvanceAfterBatch(_ context.Context, attempt watermark.BatchAdvance) (watermark.AdvanceResult, error) {
	s.advances = append(s.advances, attempt)
	if s.advanceErr != nil {
		return watermark.AdvanceResult{Cursor: s.cursor}, s.advanceErr
	}
	s.cursor = attempt.ProposedCursor
	return watermark.AdvanceResult{Advanced: true, Cursor: s.cursor}, nil
}

func (s *fakeWatermarkStore) AdvanceCompareAndSwap(context.Context, watermark.SourceStream, watermark.CursorEnvelope, watermark.CursorEnvelope) (watermark.AdvanceResult, error) {
	return watermark.AdvanceResult{}, errors.New("not used")
}

func (s *fakeWatermarkStore) RecordRunMetadata(context.Context, watermark.SourceStream, watermark.SyncRunMetadata) error {
	return nil
}

func (s *fakeWatermarkStore) LoadStreamStatus(context.Context, watermark.SourceStream) (watermark.StreamStatus, error) {
	return watermark.StreamStatus{Cursor: &s.cursor}, nil
}

func (s *fakeWatermarkStore) TryAcquireStreamLock(context.Context, watermark.SourceStream) (watermark.StreamLock, watermark.LockOutcome, error) {
	return nil, watermark.LockOutcome{}, errors.New("not used")
}

func (s *fakeWatermarkStore) ResetCursor(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *fakeWatermarkStore) PurgeStream(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *fakeWatermarkStore) Restart(context.Context) (watermark.Store, error) {
	return s, nil
}

func (s *fakeWatermarkStore) InjectAtomicWriteFailure(context.Context, watermark.SourceStream) error {
	s.advanceErr = errors.New("injected atomic write failure")
	return nil
}

func (s *fakeWatermarkStore) DataDirectory() string {
	return ""
}

func testCloudSyncStream() watermark.SourceStream {
	return watermark.SourceStream{
		SourceSystem:   "apple_mail",
		SourceAccount:  "work@example.test",
		SourceStreamID: "mailbox:inbox",
	}
}
