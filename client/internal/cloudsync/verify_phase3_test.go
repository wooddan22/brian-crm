package cloudsync

import (
	"net/http"
	"strings"
	"testing"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/watermark"
)

func TestVerifierAcceptsOrderedAndCorrelatedResponses(t *testing.T) {
	messages := testCloudSyncMessages(2)

	verified, err := (Verifier{}).VerifyBatch(messages, UploadBatchResponse{
		StatusCode: http.StatusOK,
		Results: []ItemResult{
			{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
			{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusDuplicate},
		},
	})
	if err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
	if !verified.Safe {
		t.Fatal("Safe = false, want true")
	}
	if got, want := verified.Progress.Created, 1; got != want {
		t.Fatalf("Created = %d, want %d", got, want)
	}
	if got, want := verified.Progress.Duplicate, 1; got != want {
		t.Fatalf("Duplicate = %d, want %d", got, want)
	}
	if len(verified.ItemResults) != 2 {
		t.Fatalf("ItemResults = %#v, want two classified items", verified.ItemResults)
	}
}

func TestVerifierClassifiesCreatedDuplicateAndInvalid(t *testing.T) {
	messages := testCloudSyncMessages(3)

	verified, err := (Verifier{}).VerifyBatch(messages, UploadBatchResponse{
		StatusCode: http.StatusOK,
		Results: []ItemResult{
			{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
			{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusDuplicate},
			{ClientMessageID: "client-003", SourceMessageID: "source-003", Status: api.UploadStatusInvalid, Diagnostics: "Authorization: Bearer secret-token; /Users/daniel/private/Mail/message.emlx"},
		},
	})
	if err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
	if !verified.Safe {
		t.Fatal("Safe = false, want quarantine-eligible batch classified safe for later persistence")
	}
	if verified.Progress.Created != 1 || verified.Progress.Duplicate != 1 || verified.Progress.Invalid != 1 || verified.Progress.Quarantined != 1 {
		t.Fatalf("Progress = %#v, want created/duplicate/invalid/quarantined counts", verified.Progress)
	}
	if len(verified.Quarantines) != 1 {
		t.Fatalf("Quarantines = %#v, want one prepared quarantine", verified.Quarantines)
	}
	assertCloudSyncDiagnosticRedacted(t, verified.Quarantines[0].Diagnostics)
}

func TestVerifierRejectsMalformedJSONProtocolFailure(t *testing.T) {
	verified, err := (Verifier{}).VerifyBatch(testCloudSyncMessages(1), UploadBatchResponse{
		StatusCode: http.StatusOK,
		Body:       `{"results":[`,
	})
	if err == nil {
		t.Fatal("VerifyBatch() error = nil, want malformed JSON protocol failure")
	}
	if verified.Safe {
		t.Fatal("Safe = true, want false")
	}
	assertCloudSyncDiagnosticRedacted(t, err.Error())
}

func TestVerifierRejectsUnknownStatus(t *testing.T) {
	verified, err := (Verifier{}).VerifyBatch(testCloudSyncMessages(1), UploadBatchResponse{
		StatusCode: http.StatusOK,
		Results: []ItemResult{{
			ClientMessageID: "client-001",
			SourceMessageID: "source-001",
			Status:          api.UploadStatus("accepted"),
		}},
	})
	if err == nil {
		t.Fatal("VerifyBatch() error = nil, want unknown status failure")
	}
	if verified.Progress.Error == 0 {
		t.Fatalf("Progress = %#v, want error count", verified.Progress)
	}
}

func TestVerifierRejectsDuplicateMissingAndExtraCorrelation(t *testing.T) {
	tests := []struct {
		name    string
		results []ItemResult
	}{
		{
			name: "duplicate correlation",
			results: []ItemResult{
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusDuplicate},
			},
		},
		{
			name:    "missing result",
			results: []ItemResult{{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated}},
		},
		{
			name: "extra result",
			results: []ItemResult{
				{ClientMessageID: "client-001", SourceMessageID: "source-001", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-002", SourceMessageID: "source-002", Status: api.UploadStatusCreated},
				{ClientMessageID: "client-extra", SourceMessageID: "source-extra", Status: api.UploadStatusCreated},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verified, err := (Verifier{}).VerifyBatch(testCloudSyncMessages(2), UploadBatchResponse{
				StatusCode: http.StatusOK,
				Results:    tt.results,
			})
			if err == nil {
				t.Fatal("VerifyBatch() error = nil, want correlation failure")
			}
			if verified.Safe {
				t.Fatal("Safe = true, want false")
			}
		})
	}
}

func TestSanitizeDiagnosticRedactsSensitiveSurfaces(t *testing.T) {
	input := "Authorization: Bearer raw-device-token-secret\n" +
		"PAIR-123456 message body: private customer body; " +
		"Message-ID: <secret@example.test>; /Users/daniel/private/Mail/message.emlx"

	got := SanitizeDiagnostic(input)
	assertCloudSyncDiagnosticRedacted(t, got)
	if strings.TrimSpace(got) == "" {
		t.Fatal("SanitizeDiagnostic() returned empty diagnostic")
	}
}

func assertCloudSyncDiagnosticRedacted(t *testing.T, value string) {
	t.Helper()
	for _, forbidden := range []string{
		"raw-device-token",
		"raw-device-token-secret",
		"PAIR-123456",
		"private customer body",
		"Authorization:",
		"Bearer ",
		"/Users/daniel/private",
		"Message-ID:",
	} {
		if strings.Contains(value, forbidden) {
			t.Fatalf("diagnostic leaked %q in %q", forbidden, value)
		}
	}
}

func verifierTestCursor(value string) watermark.CursorEnvelope {
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values:       map[string]string{"cursor": value},
	}
}
