package cloudsync

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/watermark"
)

func TestStandardRetryPolicyRetryableFailures(t *testing.T) {
	policy := StandardRetryPolicy{}
	for _, tt := range []struct {
		name    string
		failure BatchFailure
	}{
		{name: "transport error", failure: BatchFailure{Err: errors.New("connection reset")}},
		{name: "timeout flag", failure: BatchFailure{TimedOut: true}},
		{name: "request timeout status", failure: BatchFailure{StatusCode: http.StatusRequestTimeout}},
		{name: "too many requests", failure: BatchFailure{StatusCode: http.StatusTooManyRequests}},
		{name: "server error", failure: BatchFailure{StatusCode: http.StatusInternalServerError}},
		{name: "unavailable", failure: BatchFailure{StatusCode: http.StatusServiceUnavailable}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !policy.IsRetryable(tt.failure) {
				t.Fatalf("IsRetryable(%#v) = false, want true", tt.failure)
			}
		})
	}
}

func TestStandardRetryPolicyNonRetryableFailures(t *testing.T) {
	policy := StandardRetryPolicy{}
	for _, status := range []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusRequestEntityTooLarge,
		http.StatusOK,
		http.StatusCreated,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			if policy.IsRetryable(BatchFailure{StatusCode: status}) {
				t.Fatalf("IsRetryable(status=%d) = true, want false", status)
			}
		})
	}
}

func TestRunPreservesPayloadFingerprintAcrossRetries(t *testing.T) {
	transport := &scriptedRetryTransport{
		responses: []scriptedRetryResponse{
			{response: UploadBatchResponse{StatusCode: http.StatusServiceUnavailable}},
			{response: UploadBatchResponse{StatusCode: http.StatusOK}},
		},
	}
	client := NewClient(Config{Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:    "https://crm.example.test",
		DeviceToken:   "device-token",
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(1),
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(result.Requests) != 2 {
		t.Fatalf("request count = %d, want 2", len(result.Requests))
	}
	if result.Requests[0].PayloadFingerprint != result.Requests[1].PayloadFingerprint {
		t.Fatalf("payload fingerprints changed across retry: %#v", result.Requests)
	}
	if !reflect.DeepEqual(result.Requests[0].Messages, result.Requests[1].Messages) {
		t.Fatalf("retry mutated payload: first=%#v second=%#v", result.Requests[0].Messages, result.Requests[1].Messages)
	}
}

func TestRunExhaustsRetryBudgetAfterThreeTotalAttempts(t *testing.T) {
	transport := &scriptedRetryTransport{
		responses: []scriptedRetryResponse{
			{response: UploadBatchResponse{StatusCode: http.StatusServiceUnavailable}},
			{response: UploadBatchResponse{StatusCode: http.StatusServiceUnavailable}},
			{response: UploadBatchResponse{StatusCode: http.StatusServiceUnavailable}},
			{response: UploadBatchResponse{StatusCode: http.StatusOK}},
		},
	}
	client := NewClient(Config{Transport: transport})
	initialCursor := testCursor("cursor-000")

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:    "https://crm.example.test",
		DeviceToken:   "device-token",
		InitialCursor: initialCursor,
		Messages:      testCloudSyncMessages(1),
	})
	if err == nil {
		t.Fatal("Run() error = nil, want retry budget exhaustion")
	}
	if len(result.Requests) != DefaultAttempts {
		t.Fatalf("request count = %d, want %d", len(result.Requests), DefaultAttempts)
	}
	if result.Progress.RetriedBatches != DefaultAttempts-1 {
		t.Fatalf("RetriedBatches = %d, want %d", result.Progress.RetriedBatches, DefaultAttempts-1)
	}
	if !reflect.DeepEqual(result.Watermark, initialCursor) {
		t.Fatalf("Watermark = %#v, want unchanged %#v", result.Watermark, initialCursor)
	}
}

func TestStandardRetryPolicyBackoffScheduleIsBoundedAndJittered(t *testing.T) {
	delays, err := (StandardRetryPolicy{}).BackoffSchedule(3)
	if err != nil {
		t.Fatalf("BackoffSchedule() error = %v", err)
	}
	if len(delays) != 2 {
		t.Fatalf("delay count = %d, want 2", len(delays))
	}
	if delays[0] < 800*time.Millisecond || delays[0] > 1500*time.Millisecond {
		t.Fatalf("first delay = %v, want bounded near 1s", delays[0])
	}
	if delays[1] <= delays[0] {
		t.Fatalf("delays = %#v, want exponential increase", delays)
	}
	for _, delay := range delays {
		if delay <= 0 || delay > 10*time.Second {
			t.Fatalf("delay = %v, want positive and capped at 10s", delay)
		}
	}
	if delays[0] == time.Second && delays[1] == 2*time.Second {
		t.Fatalf("delays = %#v, want deterministic jitter", delays)
	}
}

func TestRunUnauthorizedStopsRetriesAndRequiresUserAction(t *testing.T) {
	transport := &scriptedRetryTransport{
		responses: []scriptedRetryResponse{
			{response: UploadBatchResponse{StatusCode: http.StatusUnauthorized}},
			{response: UploadBatchResponse{StatusCode: http.StatusOK}},
		},
	}
	client := NewClient(Config{Transport: transport})
	initialCursor := testCursor("cursor-000")

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:    "https://crm.example.test",
		DeviceToken:   "device-token",
		InitialCursor: initialCursor,
		Messages:      testCloudSyncMessages(1),
	})
	if err == nil {
		t.Fatal("Run() error = nil, want unauthorized failure")
	}
	if len(result.Requests) != 1 {
		t.Fatalf("request count = %d, want no retry", len(result.Requests))
	}
	if result.ConnectionState != ConnectionStateUnauthorized {
		t.Fatalf("ConnectionState = %q, want unauthorized", result.ConnectionState)
	}
	if !result.RequiresUserAction {
		t.Fatal("RequiresUserAction = false, want true")
	}
	if !reflect.DeepEqual(result.Watermark, initialCursor) {
		t.Fatalf("Watermark = %#v, want unchanged %#v", result.Watermark, initialCursor)
	}
}

func TestRunMalformedRequestLevelResponseIsNonRetryable(t *testing.T) {
	transport := &scriptedRetryTransport{
		responses: []scriptedRetryResponse{
			{response: UploadBatchResponse{StatusCode: http.StatusOK, Body: `{"results":[`}},
			{response: UploadBatchResponse{StatusCode: http.StatusOK}},
		},
	}
	client := NewClient(Config{Transport: transport})

	result, err := client.Run(context.Background(), RunRequest{
		APIBaseURL:  "https://crm.example.test",
		DeviceToken: "device-token",
		Messages:    testCloudSyncMessages(1),
	})
	if err == nil {
		t.Fatal("Run() error = nil, want malformed response failure")
	}
	if len(result.Requests) != 1 {
		t.Fatalf("request count = %d, want no retry", len(result.Requests))
	}
	if result.Progress.RetriedBatches != 0 {
		t.Fatalf("RetriedBatches = %d, want 0", result.Progress.RetriedBatches)
	}
	if strings.Contains(result.Progress.LastError, `{"results"`) {
		t.Fatalf("LastError = %q, want sanitized request-level error", result.Progress.LastError)
	}
}

type scriptedRetryTransport struct {
	requests  []UploadBatchRequest
	responses []scriptedRetryResponse
}

type scriptedRetryResponse struct {
	response UploadBatchResponse
	err      error
}

func (t *scriptedRetryTransport) UploadBatch(_ context.Context, req UploadBatchRequest) (UploadBatchResponse, error) {
	t.requests = append(t.requests, req)
	if len(t.responses) == 0 {
		return UploadBatchResponse{StatusCode: http.StatusOK, Results: synthesizedCreatedResults(req.Messages)}, nil
	}
	next := t.responses[0]
	t.responses = t.responses[1:]
	if next.response.StatusCode == http.StatusOK && len(next.response.Results) == 0 {
		next.response.Results = synthesizedCreatedResults(req.Messages)
	}
	return next.response, next.err
}

func testCursor(value string) watermark.CursorEnvelope {
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values:       map[string]string{"cursor": value},
	}
}
