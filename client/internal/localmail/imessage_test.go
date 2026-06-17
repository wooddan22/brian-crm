package localmail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestIMessageProbeCompatibilitySupportedFixtureSchemas(t *testing.T) {
	reader := IMessageReader{}
	for _, layout := range []string{"macos14-sonoma-messages", "macos15-sequoia-messages"} {
		t.Run(layout, func(t *testing.T) {
			report, err := reader.ProbeCompatibility(context.Background(), IMessageStore{Layout: layout})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan || report.Status != IMessageStatusSupported {
				t.Fatalf("report = %#v, want supported and eligible", report)
			}
		})
	}
}

func TestIMessageProbeCompatibilityMissingRequiredSchemaParts(t *testing.T) {
	reader := IMessageReader{}
	for _, missing := range []string{
		"message",
		"message.guid",
		"message.text",
		"message.date",
		"message.is_from_me",
		"handle",
		"handle.id",
		"chat",
		"chat.chat_identifier",
		"chat_message_join",
		"message_attachment_join",
	} {
		t.Run(missing, func(t *testing.T) {
			report, err := reader.ProbeCompatibility(context.Background(), IMessageStore{
				Layout:          "macos15-sequoia-messages",
				MissingRequired: []string{missing},
			})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if report.Supported || report.EligibleForScan || report.Status != IMessageStatusUnsupportedSchema {
				t.Fatalf("report = %#v, want unsupported schema and not eligible", report)
			}
		})
	}
}

func TestIMessagePermissionDeniedProbeAndScanAreRecoverable(t *testing.T) {
	reader := IMessageReader{}
	store := IMessageStore{Layout: "macos15-sequoia-messages", PermissionDenied: true}

	report, err := reader.ProbeCompatibility(context.Background(), store)
	if !errors.Is(err, ErrIMessagePermissionDenied) {
		t.Fatalf("ProbeCompatibility() error = %v, want permission sentinel", err)
	}
	if report.Status != IMessageStatusPermissionDenied || report.EligibleForScan {
		t.Fatalf("report = %#v, want permission denied and not eligible", report)
	}

	result, err := reader.Scan(context.Background(), IMessageScanRequest{Store: store})
	if !errors.Is(err, ErrIMessagePermissionDenied) {
		t.Fatalf("Scan() error = %v, want permission sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != IMessageStatusPermissionDenied || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want recoverable permission failure without watermark advance", result)
	}
}

func TestIMessageOpenTraceIsReadOnly(t *testing.T) {
	trace, err := IMessageReader{}.OpenTrace(context.Background(), IMessageStore{Layout: "macos15-sequoia-messages"})
	if err != nil {
		t.Fatalf("OpenTrace() error = %v", err)
	}
	if !trace.SQLiteReadOnly {
		t.Fatalf("SQLiteReadOnly = false, want true")
	}
	if len(trace.WriteOperations) != 0 {
		t.Fatalf("WriteOperations = %#v, want none", trace.WriteOperations)
	}
}

func TestIMessageUnsupportedSchemaScanStopsBeforeExtraction(t *testing.T) {
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout:          "macos15-sequoia-messages",
			MissingRequired: []string{"chat_message_join"},
			Records: []IMessageRecord{{
				RowID:    1,
				GUID:     "would-not-be-read",
				BodyText: "private body",
			}},
		},
	})
	if !errors.Is(err, ErrIMessageUnsupportedSchema) {
		t.Fatalf("Scan() error = %v, want unsupported schema sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != IMessageStatusUnsupportedSchema {
		t.Fatalf("result = %#v, want recoverable unsupported source failure", result)
	}
	if len(result.Communications) != 0 || len(result.Chunks) != 0 || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want no extraction output or watermark advance", result)
	}
	if result.CursorProposal != (IMessageCursor{}) {
		t.Fatalf("CursorProposal = %#v, want zero cursor", result.CursorProposal)
	}
}

func TestIMessageDiagnosticSanitizer(t *testing.T) {
	inputs := []string{
		"Customer iMessage secret should not appear",
		"/Users/person/Library/Messages/Attachments/secret.png",
		"Bearer raw-token",
		"PAIR-SECRET",
		"unrelated chat.db content",
		"missing required schema message.guid",
	}

	got := strings.Join(sanitizeIMessageDiagnostics(inputs), "\n")
	for _, forbidden := range []string{
		"Customer iMessage secret",
		"/Users/person/Library/Messages/Attachments",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"unrelated chat.db content",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("sanitized diagnostics leaked %q in %q", forbidden, got)
		}
	}
	if !strings.Contains(got, "missing required schema message.guid") {
		t.Fatalf("sanitized diagnostics = %q, want safe schema diagnostic retained", got)
	}
}

func TestIMessageEditMarkerBuildsRevisionIdentity(t *testing.T) {
	record := imessageTestRecord(201, "edited-guid")
	record.PreviouslySynced = true
	record.EditMarker = "  2026-06-15T10:45:00Z  "

	result := mustScanIMessageLocal(t, []IMessageRecord{record})

	if len(result.Communications) != 1 {
		t.Fatalf("communications = %#v, want one edit revision", result.Communications)
	}
	comm := result.Communications[0]
	if comm.SourceMessageID != "edited-guid#edit:2026-06-15T10:45:00Z" || comm.ClientMessageID != comm.SourceMessageID {
		t.Fatalf("identity = client %q source %q, want deterministic edit revision identity", comm.ClientMessageID, comm.SourceMessageID)
	}
	if result.CursorProposal.TieBreakerIdentity != comm.SourceMessageID {
		t.Fatalf("cursor tie breaker = %q, want revision identity", result.CursorProposal.TieBreakerIdentity)
	}
	if result.Metadata.EditRevisions != 1 {
		t.Fatalf("EditRevisions = %d, want 1", result.Metadata.EditRevisions)
	}
}

func TestIMessagePreviouslySyncedChangedTextWithoutMarkerIsSuppressed(t *testing.T) {
	record := imessageTestRecord(202, "changed-no-marker")
	record.PreviouslySynced = true
	record.ChangedTextWithoutEditMarker = true
	record.BodyText = "changed private text"

	result := mustScanIMessageLocal(t, []IMessageRecord{record})

	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want already-synced row suppressed without edit marker", result.Communications)
	}
	if result.Metadata.EditRevisions != 0 || result.Metadata.Emitted != 0 {
		t.Fatalf("metadata = %#v, want no invented edit revision or emission", result.Metadata)
	}
}

func TestIMessageAttachmentOnlyMessageEmitsMetadataOnlyCommunication(t *testing.T) {
	record := imessageTestRecord(203, "attachment-only")
	record.BodyText = ""
	record.Attachments = []IMessageAttachment{{
		AttachmentID:   "attachment-203",
		Filename:       "proposal.pdf",
		MIMEType:       "application/pdf",
		ByteSize:       12000,
		TransferState:  "complete",
		LocalPath:      "/Users/person/Library/Messages/Attachments/proposal.pdf",
		BinaryContents: "%PDF raw bytes",
	}}

	result := mustScanIMessageLocal(t, []IMessageRecord{record})

	if len(result.Communications) != 1 {
		t.Fatalf("communications = %#v, want attachment-only communication", result.Communications)
	}
	comm := result.Communications[0]
	if comm.BodyText != "" {
		t.Fatalf("BodyText = %q, want empty body", comm.BodyText)
	}
	if len(comm.AttachmentMetadata) != 1 {
		t.Fatalf("AttachmentMetadata = %#v, want one projected attachment", comm.AttachmentMetadata)
	}
	if result.Metadata.AttachmentOnly != 1 {
		t.Fatalf("AttachmentOnly = %d, want 1", result.Metadata.AttachmentOnly)
	}
}

func TestIMessageAttachmentMetadataProjectionIsLightweightAndBasenameOnly(t *testing.T) {
	record := imessageTestRecord(204, "attachment-metadata")
	record.Attachments = []IMessageAttachment{{
		AttachmentID:   "attachment-204",
		Filename:       "/Users/person/Library/Messages/Attachments/quote image.png",
		MIMEType:       "image/png",
		UTI:            "public.png",
		ByteSize:       4096,
		TransferState:  "complete",
		LocalPath:      "/Users/person/Library/Messages/Attachments/secret/quote image.png",
		BinaryContents: "raw png bytes",
	}}

	result := mustScanIMessageLocal(t, []IMessageRecord{record})

	comm := result.Communications[0]
	if len(comm.AttachmentMetadata) != 1 {
		t.Fatalf("AttachmentMetadata = %#v, want one projected attachment", comm.AttachmentMetadata)
	}
	meta := comm.AttachmentMetadata[0]
	if meta.AttachmentID != "attachment-204" || meta.FilenameBase != "quote image.png" || meta.MIMEType != "image/png" || meta.UTI != "public.png" || meta.ByteSize != 4096 || meta.TransferState != "complete" {
		t.Fatalf("AttachmentMetadata = %#v, want whitelisted structural fields", meta)
	}
	leakSurface := strings.Join(append(append([]string{comm.BodyText}, comm.LocalAttachmentPaths...), comm.BinaryAttachmentContents...), " ")
	if strings.Contains(leakSurface, "/Users/person/Library/Messages/Attachments") || strings.Contains(leakSurface, "raw png bytes") {
		t.Fatalf("emitted communication leaked attachment path or bytes: %#v", comm)
	}
}

func TestIMessageAttachmentDiagnosticsAreRedacted(t *testing.T) {
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout:  "macos15-sequoia-messages",
			Records: []IMessageRecord{imessageTestRecord(205, "privacy-attachment")},
			DiagnosticInputs: []string{
				"/Users/person/Library/Messages/Attachments/secret.png",
				"attachment bytes raw-private-content",
			},
		},
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	got := strings.Join(result.Diagnostics, "\n")
	for _, forbidden := range []string{"/Users/person/Library/Messages/Attachments", "raw-private-content", "attachment bytes"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("diagnostics leaked %q in %q", forbidden, got)
		}
	}
}

func mustScanIMessageLocal(t *testing.T, records []IMessageRecord) IMessageScanResult {
	t.Helper()
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout:  "macos15-sequoia-messages",
			Records: records,
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	return result
}

func imessageTestRecord(rowID int64, guid string) IMessageRecord {
	return IMessageRecord{
		RowID:              rowID,
		GUID:               guid,
		OccurredAt:         time.Date(2026, 6, 15, 10, int(rowID%60), 0, 0, time.UTC),
		IsFromMe:           boolPtr(false),
		ChatID:             "chat-direct",
		ParticipantHandles: []string{"+15551230000", "user@icloud.example"},
		SourceAccount:      "user@icloud.example",
		BodyText:           "Fixture iMessage body",
	}
}

func boolPtr(value bool) *bool {
	return &value
}
