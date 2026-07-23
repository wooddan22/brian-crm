package manualsync

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
)

func TestAppleMailSourceRunnerContinuesSafeStreamsAfterIsolatedStreamFailure(t *testing.T) {
	cloud := &phase4CloudSync{}
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter: phase3AppleMailAdapter{result: AppleMailScanResult{
			Streams:        []Stream{{ID: "inbox", Eligible: true, MessageCount: 1}, {ID: "sent", Eligible: true, MessageCount: 1}, {ID: "archive", Eligible: true, MessageCount: 1}},
			Chunks:         phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 1}, {ID: "sent", Eligible: true, MessageCount: 1}, {ID: "archive", Eligible: true, MessageCount: 1}}).Chunks,
			StreamFailures: map[string]FailureKind{"sent": FailureStreamLocal},
		}},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if result.Summary.Status != syncengine.SourcePartialFailure {
		t.Fatalf("summary status = %q, want partial failure", result.Summary.Status)
	}
	if got, want := phase3CloudStreamIDs(cloud.requests), []string{"inbox", "archive"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("uploaded streams = %#v, want safe streams after isolated failure %#v", got, want)
	}
	if result.Created != 2 || result.Errors != 1 {
		t.Fatalf("Created/Errors = %d/%d, want safe progress plus one stream error", result.Created, result.Errors)
	}
	if result.DurableWatermark != "cursor-003" {
		t.Fatalf("DurableWatermark = %q, want later safe stream cursor", result.DurableWatermark)
	}
}

func TestAppleMailSourceRunnerCloudFailureMatrixPreservesCursorAndRetryableWork(t *testing.T) {
	tests := []struct {
		name              string
		cloudResult       cloudsync.RunResult
		cloudErr          error
		wantStatus        syncengine.SourceStatus
		wantSharedBlocker syncengine.SharedBlocker
		wantUserAction    bool
	}{
		{
			name: "401",
			cloudResult: cloudsync.RunResult{
				ConnectionState:         cloudsync.ConnectionStateUnauthorized,
				RequiresUserAction:      true,
				PendingSourceMessageIDs: []string{"inbox-message-001"},
			},
			cloudErr:          errors.New("request failed with status 401"),
			wantStatus:        syncengine.SourceFailed,
			wantSharedBlocker: syncengine.BlockerUnauthorized,
			wantUserAction:    true,
		},
		{
			name: "403",
			cloudResult: cloudsync.RunResult{
				ConnectionState:         cloudsync.ConnectionStateUnauthorized,
				RequiresUserAction:      true,
				PendingSourceMessageIDs: []string{"inbox-message-001"},
			},
			cloudErr:          errors.New("request failed with status 403"),
			wantStatus:        syncengine.SourceFailed,
			wantSharedBlocker: syncengine.BlockerUnauthorized,
			wantUserAction:    true,
		},
		{
			name: "retryable network exhaustion",
			cloudResult: cloudsync.RunResult{
				Backoffs:                []time.Duration{time.Second, 2 * time.Second},
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("temporary network failure"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "timeout",
			cloudResult: cloudsync.RunResult{
				Backoffs:                []time.Duration{time.Second, 2 * time.Second},
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("request timed out"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "429",
			cloudResult: cloudsync.RunResult{
				Backoffs:                []time.Duration{time.Second, 2 * time.Second},
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("request failed with status 429"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "503",
			cloudResult: cloudsync.RunResult{
				Backoffs:                []time.Duration{time.Second, 2 * time.Second},
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("request failed with status 503"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "malformed response",
			cloudResult: cloudsync.RunResult{
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("protocol error: malformed success response"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "unsafe item result",
			cloudResult: cloudsync.RunResult{
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Error: 1},
			},
			cloudErr:   errors.New("unsafe item result: error"),
			wantStatus: syncengine.SourceFailed,
		},
		{
			name: "quarantine persistence failure",
			cloudResult: cloudsync.RunResult{
				PendingSourceMessageIDs: []string{"inbox-message-001"},
				Progress:                cloudsync.Progress{Attempted: 1, Invalid: 1, Error: 1},
			},
			cloudErr:   errors.New("durable quarantine failed"),
			wantStatus: syncengine.SourceFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cloud := &phase4CloudSync{results: []phase4CloudResult{{result: tt.cloudResult, err: tt.cloudErr}}}
			runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
				Adapter:        phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 1}})},
				CloudSync:      cloud,
				APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
				TokenProvider:  phase3TokenProvider("device-token"),
				WatermarkStore: &phase3WatermarkStore{},
			})

			result, err := runner.RunSource(context.Background(), syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
			if err != nil {
				t.Fatalf("RunSource() error = %v, want source-local failure result", err)
			}

			if result.Summary.Status != tt.wantStatus {
				t.Fatalf("summary status = %q, want %q", result.Summary.Status, tt.wantStatus)
			}
			if result.SharedBlocker != tt.wantSharedBlocker {
				t.Fatalf("SharedBlocker = %q, want %q", result.SharedBlocker, tt.wantSharedBlocker)
			}
			if result.RequiresUserAction != tt.wantUserAction {
				t.Fatalf("RequiresUserAction = %v, want %v", result.RequiresUserAction, tt.wantUserAction)
			}
			if result.DurableWatermark != "" {
				t.Fatalf("DurableWatermark = %q, want no failed-batch advancement", result.DurableWatermark)
			}
			if !reflect.DeepEqual(result.RetryEligibleWork, []string{"inbox-message-001"}) {
				t.Fatalf("RetryEligibleWork = %#v, want failed source message", result.RetryEligibleWork)
			}
		})
	}
}

func TestAppleMailSourceRunnerContextCancellationStopsAfterCurrentBatch(t *testing.T) {
	cloud := &phase4CloudSync{cancelAfterCalls: 1}
	ctx, cancel := context.WithCancel(context.Background())
	cloud.cancel = cancel
	runner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:        phase3AppleMailAdapter{result: phase3ScanResult([]Stream{{ID: "inbox", Eligible: true, MessageCount: 205}})},
		CloudSync:      cloud,
		APIURLProvider: phase3APIURLProvider("https://crm.example.test"),
		TokenProvider:  phase3TokenProvider("device-token"),
		WatermarkStore: &phase3WatermarkStore{},
	})

	result, err := runner.RunSource(ctx, syncengine.SourceRunRequest{Trigger: syncengine.TriggerManual})
	if err != nil {
		t.Fatalf("RunSource() error = %v", err)
	}

	if result.Summary.Status != syncengine.SourceCanceled {
		t.Fatalf("summary status = %q, want canceled", result.Summary.Status)
	}
	if len(cloud.requests) != 1 {
		t.Fatalf("cloud requests = %d, want cancellation before further upload", len(cloud.requests))
	}
	if result.DurableWatermark != "cursor-100" {
		t.Fatalf("DurableWatermark = %q, want completed batch watermark preserved", result.DurableWatermark)
	}
}

type phase4CloudResult struct {
	result cloudsync.RunResult
	err    error
}

type phase4CloudSync struct {
	requests         []cloudsync.RunRequest
	results          []phase4CloudResult
	cancel           context.CancelFunc
	cancelAfterCalls int
}

func (c *phase4CloudSync) Run(ctx context.Context, req cloudsync.RunRequest) (cloudsync.RunResult, error) {
	c.requests = append(c.requests, req)
	if len(c.results) > 0 {
		item := c.results[0]
		c.results = c.results[1:]
		return item.result, item.err
	}
	watermarkCursor := req.InitialCursor
	if len(req.Messages) > 0 {
		watermarkCursor = req.Messages[len(req.Messages)-1].ProposedCursor
	}
	result := cloudsync.RunResult{
		Watermark: watermarkCursor,
		Progress:  cloudsync.Progress{State: cloudsync.RunStateSucceeded, Attempted: len(req.Messages), Created: len(req.Messages)},
	}
	if c.cancel != nil && c.cancelAfterCalls > 0 && len(c.requests) == c.cancelAfterCalls {
		c.cancel()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}
