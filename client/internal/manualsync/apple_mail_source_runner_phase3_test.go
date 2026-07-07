package manualsync

import (
	"context"
	"database/sql"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

func TestAppleMailSourceRunnerUploadsEligibleStreamsToConfiguredAPI(t *testing.T) {
	cloud := &phase3CloudSync{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:        phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 1}, {ID: "sent", Eligible: true, MessageCount: 1}})},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if result.Summary.Name != syncengine.SourceAppleMail || result.Summary.Status != syncengine.SourceSucceeded {
		t.Fatalf("summary = %#v, want successful Apple Mail source", result.Summary)
	}
	if got := phase3CloudStreamIDs(cloud.requests); !reflect.DeepEqual(got, []string{"inbox", "sent"}) {
		t.Fatalf("uploaded streams = %#v, want inbox and sent", got)
	}
	for _, req := range cloud.requests {
		if req.APIBaseURL != "https://crm.example.test" || req.DeviceToken != "device-token" {
			t.Fatalf("request config = %#v, want configured API URL and token", req)
		}
	}
	if result.Attempted != 2 || result.Created != 2 {
		t.Fatalf("counts attempted/created = %d/%d, want 2/2", result.Attempted, result.Created)
	}
	if result.DurableWatermark != "cursor-002" {
		t.Fatalf("DurableWatermark = %q, want cursor-002", result.DurableWatermark)
	}
}

func TestAppleMailSourceRunnerAttemptsEligibleStreamsAndSkipsIneligible(t *testing.T) {
	cloud := &phase3CloudSync{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter: phase3AppleMailAdapter{result: phase3ScanResult([]Stream{
			{ID: "account-a/inbox", Eligible: true, MessageCount: 2},
			{ID: "account-a/trash", Eligible: false, MessageCount: 2},
			{ID: "account-b/archive", Eligible: true, MessageCount: 1},
		})},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	_, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if got, want := phase3CloudStreamIDs(cloud.requests), []string{"account-a/inbox", "account-b/archive"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("uploaded streams = %#v, want eligible streams %#v", got, want)
	}
}

func TestAppleMailSourceRunnerSplitsUploadsAtCloudMaxBatchSize(t *testing.T) {
	cloud := &phase3CloudSync{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter: phase3AppleMailAdapter{result: AppleMailScanResult{
			Streams: []Stream{{ID: "inbox", Eligible: true, MessageCount: 205}},
			Chunks: []AppleMailMessageChunk{{
				StreamID: "inbox",
				Messages: phase3CloudMessages("inbox", 1, 205, phase3Cursor("inbox", 205, "cursor-205")),
			}},
		}},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	_, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if got, want := phase3CloudBatchSizes(cloud.requests), []int{100, 100, 5}; !reflect.DeepEqual(got, want) {
		t.Fatalf("batch sizes = %#v, want %#v", got, want)
	}
}

func TestAppleMailSourceRunnerUsesChunkProposedCursorForSafeWatermark(t *testing.T) {
	cloud := &phase3CloudSync{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:        phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 205}})},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	got := make([]string, 0, len(cloud.requests))
	for _, req := range cloud.requests {
		got = append(got, req.Messages[len(req.Messages)-1].ProposedCursor.Values["label"])
	}
	if want := []string{"cursor-100", "cursor-200", "cursor-205"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("chunk proposed cursors = %#v, want %#v", got, want)
	}
	if result.DurableWatermark != "cursor-205" {
		t.Fatalf("DurableWatermark = %q, want cursor-205", result.DurableWatermark)
	}
}

func TestAppleMailSourceRunnerNoMessageRunSucceedsWithoutWatermarkMovement(t *testing.T) {
	cloud := &phase3CloudSync{}
	store := &phase3WatermarkStore{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter: phase3AppleMailAdapter{result: AppleMailScanResult{
			Streams: []Stream{{ID: "inbox", Eligible: true, MessageCount: 0}},
		}},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: store,
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if len(cloud.requests) != 0 {
		t.Fatalf("cloud requests = %d, want none for no-message success", len(cloud.requests))
	}
	if store.advanceCalls != 0 {
		t.Fatalf("watermark advances = %d, want none for no-message success", store.advanceCalls)
	}
	if result.Attempted != 0 || result.Created != 0 || result.Summary.Diagnostic != "No new Apple Mail messages to sync" {
		t.Fatalf("result = %#v, want zero-count no-op success message", result)
	}
}

func TestAppleMailSourceRunnerSurfacesBoundedChunkTelemetry(t *testing.T) {
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter: phase3AppleMailAdapter{result: AppleMailScanResult{
			Streams:                     []Stream{{ID: "inbox", Eligible: true, MessageCount: 1}},
			Chunks:                      []AppleMailMessageChunk{{StreamID: "inbox", Messages: phase3CloudMessages("inbox", 1, 1, phase3Cursor("inbox", 1, "cursor-001"))}},
			PeakBufferedMessages:        100,
			LoadedFullMailboxBeforeEmit: false,
		}},
		CloudSync:      &phase3CloudSync{},
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if !strings.Contains(result.Summary.Diagnostic, "peak_buffered_messages=100") ||
		!strings.Contains(result.Summary.Diagnostic, "loaded_full_mailbox_before_emit=false") {
		t.Fatalf("diagnostic = %q, want bounded chunk telemetry", result.Summary.Diagnostic)
	}
}

type phase3AppleMailAdapter struct {
	result AppleMailScanResult
}

func (a phase3AppleMailAdapter) DiscoverAndScan(context.Context, AppleMailDiscoverRequest) (AppleMailScanResult, error) {
	return a.result, nil
}

type phase3CloudSync struct {
	requests []cloudsync.RunRequest
}

func (c *phase3CloudSync) Run(_ context.Context, req cloudsync.RunRequest) (cloudsync.RunResult, error) {
	c.requests = append(c.requests, req)
	watermarkCursor := req.InitialCursor
	if len(req.Messages) > 0 {
		watermarkCursor = req.Messages[len(req.Messages)-1].ProposedCursor
	}
	return cloudsync.RunResult{
		Requests:  []cloudsync.UploadBatchRequest{{APIBaseURL: req.APIBaseURL, SourceStream: req.SourceStream, Messages: req.Messages}},
		Watermark: watermarkCursor,
		Progress:  cloudsync.Progress{Attempted: len(req.Messages), Created: len(req.Messages)},
	}, nil
}

type phase3APIURLProvider string

func (p phase3APIURLProvider) APIBaseURL(context.Context) (string, error) {
	return string(p), nil
}

type phase3TokenProvider string

func (p phase3TokenProvider) DeviceToken() (string, error) {
	return string(p), nil
}

type phase3WatermarkStore struct {
	cursor       watermark.CursorEnvelope
	advanceCalls int
}

func (s *phase3WatermarkStore) InitialCursor(_ context.Context, _ watermark.SourceStream, readerInitialCursor watermark.CursorEnvelope) (watermark.CursorEnvelope, error) {
	if s.cursor.Version == 0 {
		return readerInitialCursor, nil
	}
	return s.cursor, nil
}

func (s *phase3WatermarkStore) SaveCursor(_ context.Context, _ watermark.SourceStream, cursor watermark.CursorEnvelope) error {
	s.cursor = cursor
	return nil
}

func (s *phase3WatermarkStore) LoadCursor(context.Context, watermark.SourceStream) (watermark.CursorEnvelope, error) {
	if s.cursor.Version == 0 {
		return watermark.CursorEnvelope{}, sql.ErrNoRows
	}
	return s.cursor, nil
}

func (s *phase3WatermarkStore) AdvanceAfterBatch(_ context.Context, attempt watermark.BatchAdvance) (watermark.AdvanceResult, error) {
	s.advanceCalls++
	s.cursor = attempt.ProposedCursor
	return watermark.AdvanceResult{Advanced: true, Cursor: s.cursor}, nil
}

func (s *phase3WatermarkStore) AdvanceCompareAndSwap(context.Context, watermark.SourceStream, watermark.CursorEnvelope, watermark.CursorEnvelope) (watermark.AdvanceResult, error) {
	return watermark.AdvanceResult{}, nil
}

func (s *phase3WatermarkStore) RecordRunMetadata(context.Context, watermark.SourceStream, watermark.SyncRunMetadata) error {
	return nil
}

func (s *phase3WatermarkStore) LoadStreamStatus(context.Context, watermark.SourceStream) (watermark.StreamStatus, error) {
	return watermark.StreamStatus{Cursor: &s.cursor}, nil
}

func (s *phase3WatermarkStore) TryAcquireStreamLock(context.Context, watermark.SourceStream) (watermark.StreamLock, watermark.LockOutcome, error) {
	return nil, watermark.LockOutcome{}, nil
}

func (s *phase3WatermarkStore) ResetCursor(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *phase3WatermarkStore) PurgeStream(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *phase3WatermarkStore) Restart(context.Context) (watermark.Store, error) {
	return s, nil
}

func (s *phase3WatermarkStore) InjectAtomicWriteFailure(context.Context, watermark.SourceStream) error {
	return nil
}

func (s *phase3WatermarkStore) DataDirectory() string {
	return ""
}

func phase3ScanResult(streams []Stream) AppleMailScanResult {
	result := AppleMailScanResult{
		Streams:              streams,
		PeakBufferedMessages: cloudsync.MaxBatchSize,
	}
	global := 0
	for _, stream := range streams {
		if !stream.Eligible || stream.MessageCount == 0 {
			continue
		}
		for remaining := stream.MessageCount; remaining > 0; {
			size := cloudsync.MaxBatchSize
			if remaining < size {
				size = remaining
			}
			start := global + 1
			end := global + size
			cursor := phase3Cursor(stream.ID, end, "cursor-"+leftPad3(end))
			result.Chunks = append(result.Chunks, AppleMailMessageChunk{
				StreamID:       stream.ID,
				Messages:       phase3CloudMessages(stream.ID, start, end, cursor),
				ProposedCursor: cursor,
			})
			global = end
			remaining -= size
		}
	}
	return result
}

func phase3CloudMessages(streamID string, start, end int, cursor watermark.CursorEnvelope) []cloudsync.Message {
	messages := make([]cloudsync.Message, 0, end-start+1)
	for i := start; i <= end; i++ {
		sourceID := streamID + "-message-" + leftPad3(i)
		message := localmail.Message{
			ClientMessageID: "apple_mail:" + sourceID,
			SourceSystem:    string(syncengine.SourceAppleMail),
			SourceAccount:   "work@example.test",
			SourceMailbox:   streamID,
			SourceMessageID: sourceID,
			SourceKind:      "email",
		}
		messages = append(messages, cloudsync.Message{
			LocalMessage:    message,
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
			ProposedCursor:  cursor,
		})
	}
	return messages
}

func phase3Cursor(mailbox string, rowID int, label string) watermark.CursorEnvelope {
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: string(syncengine.SourceAppleMail),
		Values: map[string]string{
			"mailbox_id":             mailbox,
			"highest_rowid":          leftPad3(rowID),
			"last_source_timestamp":  time.Date(2026, 7, 7, 12, rowID%60, 0, 0, time.UTC).Format(time.RFC3339Nano),
			"tie_breaker_message_id": mailbox + "-message-" + leftPad3(rowID),
			"label":                  label,
		},
	}
}

func phase3CloudStreamIDs(requests []cloudsync.RunRequest) []string {
	ids := make([]string, 0, len(requests))
	for _, req := range requests {
		ids = append(ids, req.SourceStream.SourceStreamID)
	}
	return ids
}

func phase3CloudBatchSizes(requests []cloudsync.RunRequest) []int {
	sizes := make([]int, 0, len(requests))
	for _, req := range requests {
		sizes = append(sizes, len(req.Messages))
	}
	return sizes
}

func leftPad3(value int) string {
	if value < 10 {
		return "00" + strconv.Itoa(value)
	}
	if value < 100 {
		return "0" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}
