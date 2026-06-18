package cloudsync

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"salesdeal/client/internal/api"
)

func TestRunReportsProgressSnapshotsAndSanitizedDiagnostics(t *testing.T) {
	reporter := &recordingProgressReporter{}
	recorder := &recordingDiagnosticRecorder{}
	client := NewClient(Config{
		ProgressReporter:   reporter,
		DiagnosticRecorder: recorder,
	})

	result, err := client.Run(context.Background(), RunRequest{
		DeviceToken:   "raw-device-token-secret",
		SourceStream:  testCloudSyncStream(),
		InitialCursor: testCursor("cursor-000"),
		Messages:      testCloudSyncMessages(3),
		ResponseScript: []ScriptedBatchResponse{
			{Err: errors.New("temporary failure for Bearer raw-device-token-secret with body_text: private customer body")},
			{
				StatusCode: http.StatusOK,
				Results: []ItemResult{
					{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
					{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusDuplicate},
					{ClientMessageID: "client-003", SourceMessageID: "source-003", Status: api.UploadStatusInvalid, Diagnostics: "Raw-Headers: Message-ID: <secret@example.test>; body_text contained private customer body; /Users/daniel/private/Mail/message.emlx"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Progress.Attempted != 3 || result.Progress.Created != 1 || result.Progress.Duplicate != 1 ||
		result.Progress.Invalid != 1 || result.Progress.Quarantined != 1 || result.Progress.RetriedBatches != 1 ||
		result.Progress.State != RunStateSucceeded {
		t.Fatalf("Progress = %#v, want complete aggregate counts and succeeded state", result.Progress)
	}
	assertCloudSyncDiagnosticRedacted(t, result.Progress.LastError)
	if len(reporter.snapshots) == 0 {
		t.Fatal("progress reporter snapshots = 0, want observable run status")
	}
	last := reporter.snapshots[len(reporter.snapshots)-1]
	if last != result.Progress {
		t.Fatalf("last reported progress = %#v, want final result progress %#v", last, result.Progress)
	}
	if !progressStatesInclude(reporter.snapshots, RunStateRetrying) {
		t.Fatalf("reported states = %#v, want retrying snapshot", reporter.snapshots)
	}
	for _, snapshot := range reporter.snapshots {
		assertCloudSyncDiagnosticRedacted(t, snapshot.LastError)
	}
	if len(recorder.values) == 0 {
		t.Fatal("diagnostic recorder values = 0, want retry/quarantine diagnostics recorded")
	}
	for _, value := range recorder.values {
		assertCloudSyncDiagnosticRedacted(t, value)
	}
}

func TestRunReportsUnauthorizedProgressForMissingTokenAnd401(t *testing.T) {
	tests := []struct {
		name string
		req  RunRequest
		want ConnectionState
	}{
		{
			name: "missing token",
			req: RunRequest{
				SourceStream:  testCloudSyncStream(),
				InitialCursor: testCursor("cursor-000"),
				Messages:      testCloudSyncMessages(1),
			},
			want: ConnectionStateNotPaired,
		},
		{
			name: "unauthorized response",
			req: RunRequest{
				DeviceToken:    "raw-device-token-secret",
				SourceStream:   testCloudSyncStream(),
				InitialCursor:  testCursor("cursor-000"),
				Messages:       testCloudSyncMessages(1),
				ResponseScript: []ScriptedBatchResponse{{StatusCode: http.StatusUnauthorized}},
			},
			want: ConnectionStateUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := &recordingProgressReporter{}
			recorder := &recordingDiagnosticRecorder{}
			result, _ := NewClient(Config{
				ProgressReporter:   reporter,
				DiagnosticRecorder: recorder,
			}).Run(context.Background(), tt.req)

			if result.ConnectionState != tt.want {
				t.Fatalf("ConnectionState = %q, want %q", result.ConnectionState, tt.want)
			}
			if result.Progress.State != RunStateUnauthorized {
				t.Fatalf("Progress.State = %q, want unauthorized", result.Progress.State)
			}
			if len(reporter.snapshots) == 0 || reporter.snapshots[len(reporter.snapshots)-1].State != RunStateUnauthorized {
				t.Fatalf("reported snapshots = %#v, want final unauthorized progress", reporter.snapshots)
			}
			for _, value := range append(progressErrors(reporter.snapshots), recorder.values...) {
				assertCloudSyncDiagnosticRedacted(t, value)
			}
		})
	}
}

func TestSanitizeDiagnosticRedactsPhase5Surfaces(t *testing.T) {
	inputs := []string{
		"progress body_text contained private customer body",
		"diagnostic Authorization: Bearer raw-device-token-secret",
		"quarantine Raw-Headers: Message-ID: <secret@example.test>",
		"auth failed for Bearer raw-device-token-secret",
		"protocol body near PAIR-123456 and /Users/daniel/private/Mail/message.emlx",
		"retry request failed with body_html: private customer body",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			assertCloudSyncDiagnosticRedacted(t, SanitizeDiagnostic(input))
		})
	}
}

type recordingProgressReporter struct {
	snapshots []Progress
}

func (r *recordingProgressReporter) ReportProgress(_ context.Context, progress Progress) error {
	r.snapshots = append(r.snapshots, progress)
	return nil
}

type recordingDiagnosticRecorder struct {
	values []string
}

func (r *recordingDiagnosticRecorder) RecordDiagnostic(_ context.Context, value string) error {
	r.values = append(r.values, value)
	return nil
}

func progressStatesInclude(snapshots []Progress, state RunState) bool {
	for _, snapshot := range snapshots {
		if snapshot.State == state {
			return true
		}
	}
	return false
}

func progressErrors(snapshots []Progress) []string {
	values := make([]string, 0, len(snapshots))
	for _, snapshot := range snapshots {
		if strings.TrimSpace(snapshot.LastError) != "" {
			values = append(values, snapshot.LastError)
		}
	}
	return values
}
