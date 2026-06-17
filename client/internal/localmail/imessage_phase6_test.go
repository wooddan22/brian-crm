package localmail

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIMessageScanAggregatesMixedRunMetadata(t *testing.T) {
	invalidDirection := imessageTestRecord(301, "phase6-missing-direction")
	invalidDirection.IsFromMe = nil
	invalidTimestamp := imessageTestRecord(302, "phase6-invalid-timestamp")
	invalidTimestamp.RawDate = "not-a-date"
	missingGUID := imessageTestRecord(303, "")
	empty := imessageTestRecord(304, "phase6-empty")
	empty.BodyText = ""
	attachmentOnly := imessageTestRecord(305, "phase6-attachment-only")
	attachmentOnly.BodyText = ""
	attachmentOnly.Attachments = []IMessageAttachment{{AttachmentID: "attachment-305", Filename: "/Users/person/Library/Messages/Attachments/image.png"}}
	editRevision := imessageTestRecord(306, "phase6-edited")
	editRevision.PreviouslySynced = true
	editRevision.EditMarker = "3"
	emitted := imessageTestRecord(307, "phase6-emitted")

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout:           "macos15-sequoia-messages",
			UnsupportedCount: 2,
			PermissionErrors: 3,
			Records:          []IMessageRecord{invalidDirection, invalidTimestamp, missingGUID, empty, attachmentOnly, editRevision, emitted},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	want := IMessageScanMetadata{
		Scanned:           7,
		Emitted:           3,
		SkippedEmpty:      1,
		MissingGUID:       1,
		InvalidTimestamp:  1,
		InvalidDirection:  1,
		AttachmentOnly:    1,
		EditRevisions:     1,
		UnsupportedSchema: 2,
		PermissionErrors:  3,
	}
	if result.Metadata != want {
		t.Fatalf("metadata = %#v, want %#v", result.Metadata, want)
	}
}

func TestIMessageScanFailureMetadataCountsSourceFailures(t *testing.T) {
	permissionResult, permissionErr := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{Layout: "macos15-sequoia-messages", PermissionDenied: true},
	})
	if !errors.Is(permissionErr, ErrIMessagePermissionDenied) {
		t.Fatalf("permission Scan() error = %v, want ErrIMessagePermissionDenied", permissionErr)
	}
	if permissionResult.Metadata.PermissionErrors != 1 {
		t.Fatalf("PermissionErrors = %d, want 1", permissionResult.Metadata.PermissionErrors)
	}

	unsupportedResult, unsupportedErr := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{Layout: "macos15-sequoia-messages", MissingRequired: []string{"message.guid"}},
	})
	if !errors.Is(unsupportedErr, ErrIMessageUnsupportedSchema) {
		t.Fatalf("unsupported Scan() error = %v, want ErrIMessageUnsupportedSchema", unsupportedErr)
	}
	if unsupportedResult.Metadata.UnsupportedSchema != 1 {
		t.Fatalf("UnsupportedSchema = %d, want 1", unsupportedResult.Metadata.UnsupportedSchema)
	}
}

func TestIMessagePrivacyDiagnosticsAcrossProbeScanAndAttachments(t *testing.T) {
	store := IMessageStore{
		Layout: "macos15-sequoia-messages",
		Records: []IMessageRecord{func() IMessageRecord {
			record := imessageTestRecord(308, "phase6-private-attachment")
			record.BodyText = ""
			record.Attachments = []IMessageAttachment{{
				AttachmentID:   "attachment-308",
				Filename:       "/Users/person/Library/Messages/Attachments/secret/proposal.pdf",
				LocalPath:      "/Users/person/Library/Messages/Attachments/secret/proposal.pdf",
				BinaryContents: "raw attachment bytes",
				MIMEType:       "application/pdf",
				TransferState:  "complete",
			}}
			return record
		}()},
		DiagnosticInputs: []string{
			"Customer iMessage secret should not appear",
			"/Users/person/Library/Messages/Attachments/secret/proposal.pdf",
			"Bearer raw-token",
			"PAIR-SECRET",
			"unrelated chat.db content",
		},
	}

	report, err := IMessageReader{}.ProbeCompatibility(context.Background(), store)
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	scan, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{Store: store, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	surface := strings.Join(append(report.Diagnostics, scan.Diagnostics...), "\n")
	for _, forbidden := range []string{
		"Customer iMessage secret",
		"/Users/person/Library/Messages/Attachments",
		"raw attachment bytes",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"unrelated chat.db content",
	} {
		if strings.Contains(surface, forbidden) {
			t.Fatalf("diagnostics leaked %q in %q", forbidden, surface)
		}
	}
	comm := scan.Communications[0]
	if comm.AttachmentMetadata[0].FilenameBase != "proposal.pdf" {
		t.Fatalf("FilenameBase = %q, want basename only", comm.AttachmentMetadata[0].FilenameBase)
	}
}
