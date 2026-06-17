package localmail

import (
	"context"
	"errors"
	"strings"
	"testing"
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
