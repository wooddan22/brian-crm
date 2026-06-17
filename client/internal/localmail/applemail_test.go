package localmail

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAppleMailProbeCompatibilitySupportedLayouts(t *testing.T) {
	reader := AppleMailReader{}
	for _, layout := range []string{"macos14-sonoma", "macos15-sequoia"} {
		t.Run(layout, func(t *testing.T) {
			report, err := reader.ProbeCompatibility(context.Background(), AppleMailStore{Layout: layout})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan || report.Status != AppleMailStatusSupported {
				t.Fatalf("report = %#v, want supported and eligible", report)
			}
		})
	}
}

func TestAppleMailProbeCompatibilityUnsupportedLayout(t *testing.T) {
	report, err := AppleMailReader{}.ProbeCompatibility(context.Background(), AppleMailStore{Layout: "macos16-future"})
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	if report.Supported || report.EligibleForScan || report.Status != AppleMailStatusUnsupportedStore {
		t.Fatalf("report = %#v, want explicit unsupported status", report)
	}
}

func TestAppleMailPermissionDeniedProbeAndScanAreRecoverable(t *testing.T) {
	reader := AppleMailReader{}
	store := AppleMailStore{Layout: "macos15-sequoia", PermissionDenied: true}

	report, err := reader.ProbeCompatibility(context.Background(), store)
	if !errors.Is(err, ErrAppleMailPermissionDenied) {
		t.Fatalf("ProbeCompatibility() error = %v, want permission sentinel", err)
	}
	if report.Status != AppleMailStatusPermissionDenied || report.EligibleForScan {
		t.Fatalf("report = %#v, want permission denied and not eligible", report)
	}

	result, err := reader.Scan(context.Background(), AppleMailScanRequest{Store: store})
	if !errors.Is(err, ErrAppleMailPermissionDenied) {
		t.Fatalf("Scan() error = %v, want permission sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusPermissionDenied || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want recoverable permission failure without watermark advance", result)
	}
}

func TestAppleMailUnsupportedScanStopsBeforeExtraction(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout: "unknown-layout",
			Messages: []AppleMailRecord{{
				RowID:           1,
				SourceAccount:   "work@example.test",
				SourceMailbox:   "inbox",
				SourceMessageID: "would-not-be-read",
				BodyText:        "body",
			}},
		},
	})
	if !errors.Is(err, ErrAppleMailUnsupportedStore) {
		t.Fatalf("Scan() error = %v, want unsupported sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusUnsupportedStore {
		t.Fatalf("result = %#v, want recoverable unsupported failure", result)
	}
	if len(result.Messages) != 0 || len(result.Chunks) != 0 || result.WatermarkAdvanced {
		t.Fatalf("result = %#v, want no extraction output or watermark advance", result)
	}
}

func TestAppleMailLockedBusyRetryPolicyIsBounded(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos14-sonoma", LockedOrBusy: true},
	})
	if !errors.Is(err, ErrAppleMailLockedOrBusy) {
		t.Fatalf("Scan() error = %v, want locked/busy sentinel", err)
	}
	if !result.Recoverable || result.ErrorKind != AppleMailStatusLockedOrBusy {
		t.Fatalf("result = %#v, want recoverable locked/busy failure", result)
	}
	if result.RetryAttempts <= 0 || result.RetryAttempts > 5 {
		t.Fatalf("RetryAttempts = %d, want bounded nonzero count", result.RetryAttempts)
	}
	if result.BusyTimeout <= 0 || result.BusyTimeout > 10*time.Second {
		t.Fatalf("BusyTimeout = %s, want short timeout", result.BusyTimeout)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAppleMailOpenTraceIsReadOnly(t *testing.T) {
	trace, err := AppleMailReader{}.OpenTrace(context.Background(), AppleMailStore{Layout: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("OpenTrace() error = %v", err)
	}
	if !trace.SQLiteReadOnly || !trace.MessageFilesReadOnly {
		t.Fatalf("trace = %#v, want read-only SQLite and message files", trace)
	}
	if len(trace.WriteOperations) != 0 {
		t.Fatalf("WriteOperations = %#v, want none", trace.WriteOperations)
	}
}

func TestAppleMailDiagnosticSanitizer(t *testing.T) {
	inputs := []string{
		"Customer body secret should not appear",
		"Authorization: Bearer raw-token",
		"PAIR-SECRET",
		"Message-ID: <privacy@example.test>",
		"References: <a@example.test> <b@example.test>",
		"In-Reply-To: <a@example.test>",
		"schema column missing",
	}

	got := strings.Join(sanitizeAppleMailDiagnostics(inputs), "\n")
	for _, forbidden := range []string{
		"Customer body secret",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"Message-ID:",
		"References:",
		"In-Reply-To:",
		"<privacy@example.test>",
	} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("sanitized diagnostics leaked %q in %q", forbidden, got)
		}
	}
	if !strings.Contains(got, "schema column missing") {
		t.Fatalf("sanitized diagnostics = %q, want non-sensitive schema diagnostic retained", got)
	}
}

func TestAppleMailCompoundCursorFiltering(t *testing.T) {
	cursorTime := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{
			appleMailTestRecord(99, "inbox", "before-row", cursorTime.Add(time.Hour)),
			appleMailTestRecord(100, "inbox", "before-tie", cursorTime),
			appleMailTestRecord(100, "inbox", "zz-after-tie", cursorTime),
			appleMailTestRecord(101, "inbox", "after-row", cursorTime.Add(-time.Hour)),
			appleMailTestRecord(999, "sent", "other-mailbox", cursorTime.Add(time.Hour)),
		}},
		MailboxID: "inbox",
		Cursor: &AppleMailCursor{
			MailboxID:             "inbox",
			HighestRowID:          100,
			LastSourceTimestamp:   cursorTime,
			TieBreakerMessageID:   "before-tie",
			IncludesCompoundParts: true,
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got, want := strings.Join(appleMailMessageIDs(result.Messages), ","), "zz-after-tie,after-row"; got != want {
		t.Fatalf("emitted IDs = %q, want %q", got, want)
	}
	if result.CursorProposal.HighestRowID != 101 || result.CursorProposal.TieBreakerMessageID != "after-row" {
		t.Fatalf("CursorProposal = %#v, want final emitted cursor", result.CursorProposal)
	}
}

func TestAppleMailFirstRunLookbackBoundaryAndMaximum(t *testing.T) {
	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	boundary := now.AddDate(0, 0, -30)
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos14-sonoma", Now: now, Messages: []AppleMailRecord{
			appleMailTestRecord(1, "inbox", "before-boundary", boundary.Add(-time.Nanosecond)),
			appleMailTestRecord(2, "inbox", "at-boundary", boundary),
			appleMailTestRecord(3, "inbox", "after-boundary", boundary.Add(time.Nanosecond)),
		}},
		InitialLookbackDays: 30,
		BatchSize:           100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got, want := strings.Join(appleMailMessageIDs(result.Messages), ","), "at-boundary,after-boundary"; got != want {
		t.Fatalf("emitted IDs = %q, want %q", got, want)
	}
	if !result.InitializedFromBoundary.Equal(boundary) {
		t.Fatalf("InitializedFromBoundary = %s, want %s", result.InitializedFromBoundary, boundary)
	}

	tooLarge, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:               AppleMailStore{Layout: "macos14-sonoma", Now: now},
		InitialLookbackDays: 31,
	})
	if !errors.Is(err, ErrAppleMailLookbackTooLarge) {
		t.Fatalf("Scan() error = %v, want lookback sentinel", err)
	}
	if tooLarge.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAppleMailMailboxRoleFiltering(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout: "macos15-sequoia",
			Mailboxes: []AppleMailMailbox{
				{ID: "inbox", Role: "inbox"},
				{ID: "sent", Role: "sent"},
				{ID: "archive", Role: "archive"},
				{ID: "custom", Role: "custom"},
				{ID: "trash", Role: "trash"},
				{ID: "junk", Role: "junk"},
				{ID: "spam", Role: "spam"},
				{ID: "drafts", Role: "drafts"},
			},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got, want := strings.Join(result.ScannedMailboxIDs, ","), "archive,custom,inbox,sent"; got != want {
		t.Fatalf("ScannedMailboxIDs = %q, want %q", got, want)
	}
}

func TestAppleMailStableUpperBoundIgnoresScanMutations(t *testing.T) {
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout:                  "macos14-sonoma",
			Messages:                []AppleMailRecord{appleMailTestRecord(401, "inbox", "before-upper-bound", time.Now().UTC())},
			MessagesAddedDuringScan: []AppleMailRecord{appleMailTestRecord(402, "inbox", "after-upper-bound", time.Now().UTC())},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.UpperBoundRowID != 401 {
		t.Fatalf("UpperBoundRowID = %d, want 401", result.UpperBoundRowID)
	}
	if got, want := strings.Join(appleMailMessageIDs(result.Messages), ","), "before-upper-bound"; got != want {
		t.Fatalf("emitted IDs = %q, want %q", got, want)
	}
}

func TestAppleMailDeterministicChunkingAndPeakBuffer(t *testing.T) {
	messages := make([]AppleMailRecord, 0, 205)
	for rowID := int64(205); rowID >= 1; rowID-- {
		messages = append(messages, appleMailTestRecord(rowID, "inbox", fmt.Sprintf("message-%03d", rowID), time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC).Add(time.Duration(rowID)*time.Minute)))
	}
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos15-sequoia", Messages: messages},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Chunks) != 3 {
		t.Fatalf("chunk count = %d, want 3", len(result.Chunks))
	}
	for idx, chunk := range result.Chunks {
		if len(chunk) > 100 {
			t.Fatalf("chunk %d length = %d, want <= 100", idx, len(chunk))
		}
	}
	if result.PeakBufferedMessages > 100 {
		t.Fatalf("PeakBufferedMessages = %d, want <= 100", result.PeakBufferedMessages)
	}
	if result.LoadedFullMailboxBeforeEmit {
		t.Fatalf("LoadedFullMailboxBeforeEmit = true, want false")
	}
	if got, want := result.Messages[0].SourceMessageID, "message-001"; got != want {
		t.Fatalf("first emitted message = %q, want deterministic row order %q", got, want)
	}
}

func TestAppleMailNormalizerRequiredIdentityFields(t *testing.T) {
	occurredAt := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{{
			RowID:           901,
			SourceAccount:   " work@example.test ",
			SourceMailbox:   "inbox",
			SourceMessageID: "apple-row-901",
			SourceThreadID:  "thread-901",
			OccurredAt:      occurredAt,
			From:            Address{Email: "customer@example.test"},
			To:              []Address{{Email: "work@example.test"}},
			BodyText:        "body",
		}}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.SourceSystem != "apple_mail" || message.SourceKind != "email" {
		t.Fatalf("message source = %#v, want apple_mail email", message)
	}
	if got, want := message.ClientMessageID, "apple_mail:work@example.test:apple-row-901"; got != want {
		t.Fatalf("ClientMessageID = %q, want %q", got, want)
	}
	if message.SourceAccount != "work@example.test" || message.SourceMailbox != "inbox" || message.SourceMessageID != "apple-row-901" || message.SourceThreadID != "thread-901" {
		t.Fatalf("identity fields = %#v, want source account/mailbox/message/thread", message)
	}
	if message.SourceOccurredAt == "" || message.SourceTimestamp != message.SourceOccurredAt {
		t.Fatalf("timestamp fields = %#v, want source occurrence timestamp mirrored", message)
	}
}

func TestAppleMailNormalizerParticipantsTimestampAndSubjectDefaults(t *testing.T) {
	occurredAt := time.Date(2026, 6, 15, 14, 45, 0, 0, time.UTC)
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{Layout: "macos14-sonoma", Messages: []AppleMailRecord{{
			RowID:           902,
			SourceAccount:   "work@example.test",
			SourceMailbox:   "inbox",
			SourceMessageID: "apple-row-902",
			OccurredAt:      occurredAt,
			From:            Address{Email: "Customer@Example.Test", DisplayName: "Customer"},
			To:              []Address{{Email: "work@example.test"}},
			CC:              []Address{{Email: "cc@example.test"}},
			BCC:             []Address{{Email: "hidden@example.test"}, {Email: "WORK@example.test"}},
			BodyText:        "body",
		}}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.Subject != "" {
		t.Fatalf("Subject = %q, want empty default", message.Subject)
	}
	if message.From.Email != "Customer@Example.Test" || len(message.To) != 1 || len(message.CC) != 1 || len(message.BCC) != 2 {
		t.Fatalf("participants = %#v, want from/to/cc/bcc preserved", message)
	}
	if got, want := strings.Join(message.ParticipantHandles, ","), "cc@example.test,customer@example.test,hidden@example.test,work@example.test"; got != want {
		t.Fatalf("ParticipantHandles = %q, want %q", got, want)
	}
	if message.SourceOccurredAt != occurredAt.Format(time.RFC3339Nano) {
		t.Fatalf("SourceOccurredAt = %q, want %q", message.SourceOccurredAt, occurredAt.Format(time.RFC3339Nano))
	}
	if message.ReceivedAt == nil || !message.ReceivedAt.Equal(occurredAt) || message.SentAt != nil {
		t.Fatalf("SentAt/ReceivedAt = %v/%v, want inbound received timestamp", message.SentAt, message.ReceivedAt)
	}
}

func TestAppleMailDirectionUsesSourceIdentityAndAliasesBeforeMailboxRole(t *testing.T) {
	for _, tt := range []struct {
		name       string
		from       string
		mailbox    string
		role       string
		identities []string
	}{
		{name: "source account", from: "work@example.test", mailbox: "inbox", role: "inbox"},
		{name: "configured alias", from: "alias@example.test", mailbox: "archive", role: "archive", identities: []string{"alias@example.test"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := appleMailTestRecord(903, tt.mailbox, "identity-"+tt.name, time.Date(2026, 6, 15, 15, 0, 0, 0, time.UTC))
			record.From = Address{Email: tt.from}
			result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
				Store: AppleMailStore{
					Layout:    "macos15-sequoia",
					Mailboxes: []AppleMailMailbox{{ID: tt.mailbox, Role: tt.role}},
					Messages:  []AppleMailRecord{record},
				},
				AccountIdentities: tt.identities,
				BatchSize:         100,
			})
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			message := onlyAppleMailTestMessage(t, result.Messages)
			if message.Direction != "outbound" {
				t.Fatalf("Direction = %q, want outbound", message.Direction)
			}
			if message.SentAt == nil || message.ReceivedAt != nil {
				t.Fatalf("SentAt/ReceivedAt = %v/%v, want outbound sent timestamp", message.SentAt, message.ReceivedAt)
			}
			if len(result.Diagnostics) != 0 {
				t.Fatalf("Diagnostics = %#v, want none for identity-derived direction", result.Diagnostics)
			}
		})
	}
}

func TestAppleMailDirectionMailboxRoleFallbacks(t *testing.T) {
	for _, tt := range []struct {
		name    string
		mailbox string
		role    string
		want    string
	}{
		{name: "sent role", mailbox: "mailbox-a", role: "sent", want: "outbound"},
		{name: "inbox role", mailbox: "mailbox-b", role: "inbox", want: "inbound"},
		{name: "sent mailbox id", mailbox: "sent", want: "outbound"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := appleMailTestRecord(904, tt.mailbox, "role-"+tt.name, time.Date(2026, 6, 15, 15, 5, 0, 0, time.UTC))
			record.From = Address{Email: "other@example.test"}
			result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
				Store: AppleMailStore{
					Layout:    "macos14-sonoma",
					Mailboxes: []AppleMailMailbox{{ID: tt.mailbox, Role: tt.role}},
					Messages:  []AppleMailRecord{record},
				},
				BatchSize: 100,
			})
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if got := onlyAppleMailTestMessage(t, result.Messages).Direction; got != tt.want {
				t.Fatalf("Direction = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAppleMailAmbiguousDirectionDefaultsInboundWithSanitizedDiagnostic(t *testing.T) {
	record := appleMailTestRecord(905, "custom", "ambiguous-direction", time.Date(2026, 6, 15, 15, 10, 0, 0, time.UTC))
	record.From = Address{Email: "unknown@example.test"}
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout:    "macos15-sequoia",
			Mailboxes: []AppleMailMailbox{{ID: "custom", Role: "custom"}},
			Messages:  []AppleMailRecord{record},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got := onlyAppleMailTestMessage(t, result.Messages).Direction; got != "inbound" {
		t.Fatalf("Direction = %q, want inbound", got)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("Diagnostics = %#v, want one ambiguous-direction diagnostic", result.Diagnostics)
	}
	forbidden := []string{"unknown@example.test", "ambiguous-direction", "Message-ID:", "Bearer ", "PAIR-"}
	for _, value := range forbidden {
		if strings.Contains(result.Diagnostics[0], value) {
			t.Fatalf("diagnostic %q leaked forbidden value %q", result.Diagnostics[0], value)
		}
	}
}

func TestAppleMailDuplicateSourceIdentityPreferredMailboxIsStable(t *testing.T) {
	store := AppleMailStore{
		Layout: "macos15-sequoia",
		Mailboxes: []AppleMailMailbox{
			{ID: "archive", Role: "archive"},
			{ID: "inbox", Role: "inbox"},
			{ID: "sent", Role: "sent"},
		},
		Messages: []AppleMailRecord{
			appleMailTestRecord(910, "archive", "same-source", time.Date(2026, 6, 15, 15, 15, 0, 0, time.UTC)),
			appleMailTestRecord(911, "inbox", "same-source", time.Date(2026, 6, 15, 15, 16, 0, 0, time.UTC)),
			appleMailTestRecord(912, "archive", "archive-only", time.Date(2026, 6, 15, 15, 17, 0, 0, time.UTC)),
			appleMailTestRecord(913, "archive", "sent-preferred", time.Date(2026, 6, 15, 15, 18, 0, 0, time.UTC)),
			appleMailTestRecord(914, "sent", "sent-preferred", time.Date(2026, 6, 15, 15, 19, 0, 0, time.UTC)),
		},
	}

	first, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{Store: store, BatchSize: 100})
	if err != nil {
		t.Fatalf("first Scan() error = %v", err)
	}
	second, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{Store: store, BatchSize: 100})
	if err != nil {
		t.Fatalf("second Scan() error = %v", err)
	}
	if got, want := strings.Join(appleMailMessageIDs(first.Messages), ","), "archive-only,same-source,sent-preferred"; got != want {
		t.Fatalf("emitted IDs = %q, want %q", got, want)
	}
	for _, result := range []AppleMailScanResult{first, second} {
		if got := appleMailMailboxForMessageID(t, result.Messages, "same-source"); got != "inbox" {
			t.Fatalf("same-source mailbox = %q, want preferred inbox", got)
		}
		if got := appleMailMailboxForMessageID(t, result.Messages, "sent-preferred"); got != "sent" {
			t.Fatalf("sent-preferred mailbox = %q, want preferred sent", got)
		}
	}
}

func TestAppleMailBodyExtractionPrefersPlaintextAndRetainsHTML(t *testing.T) {
	record := appleMailTestRecord(920, "inbox", "body-both", time.Date(2026, 6, 15, 16, 0, 0, 0, time.UTC))
	record.BodyText = "Plain text wins."
	record.BodyHTML = "<p>HTML is preserved.</p>"
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{record}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.BodyText != "Plain text wins." {
		t.Fatalf("BodyText = %q, want plaintext body", message.BodyText)
	}
	if message.BodyHTML != "<p>HTML is preserved.</p>" {
		t.Fatalf("BodyHTML = %q, want retained HTML", message.BodyHTML)
	}
}

func TestAppleMailHTMLOnlyBodyFallsBackToReadableText(t *testing.T) {
	record := appleMailTestRecord(921, "inbox", "html-only", time.Date(2026, 6, 15, 16, 5, 0, 0, time.UTC))
	record.BodyText = ""
	record.BodyHTML = `<html><head><style>.x{}</style></head><body><p>Hello <strong>customer</strong></p><script>drop()</script></body></html>`
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos14-sonoma", Messages: []AppleMailRecord{record}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.BodyText != "Hello customer" {
		t.Fatalf("BodyText = %q, want readable text derived from HTML", message.BodyText)
	}
	if message.BodyHTML == "" {
		t.Fatalf("BodyHTML empty, want retained HTML")
	}
}

func TestAppleMailThreadingHeadersAreWhitelistedAndValidated(t *testing.T) {
	record := appleMailTestRecord(922, "inbox", "threading-valid", time.Date(2026, 6, 15, 16, 10, 0, 0, time.UTC))
	record.RawHeaders = map[string]string{
		"Message-ID":   "<message-922@example.test>",
		"In-Reply-To":  "<message-900@example.test>",
		"References":   "<message-899@example.test> <message-900@example.test>",
		"Subject":      "not a threading header",
		"X-Irrelevant": "not retained",
	}
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{record}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	headers := onlyAppleMailTestMessage(t, result.Messages).RawHeaders
	if len(headers) != 3 {
		t.Fatalf("RawHeaders = %#v, want only three threading headers", headers)
	}
	for _, key := range []string{"Message-ID", "In-Reply-To", "References"} {
		if headers[key] != record.RawHeaders[key] {
			t.Fatalf("RawHeaders[%q] = %q, want %q", key, headers[key], record.RawHeaders[key])
		}
	}
}

func TestAppleMailMalformedThreadingHeadersDoNotBlockMessage(t *testing.T) {
	record := appleMailTestRecord(923, "archive", "threading-malformed", time.Date(2026, 6, 15, 16, 15, 0, 0, time.UTC))
	record.SourceThreadID = "apple-thread-923"
	record.RawHeaders = map[string]string{
		"Message-ID":  "not an rfc id",
		"References":  "<ok@example.test> malformed",
		"In-Reply-To": "<reply@example.test>",
	}
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos14-sonoma", Messages: []AppleMailRecord{record}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.SourceThreadID != "apple-thread-923" || message.BodyText == "" {
		t.Fatalf("message = %#v, want emitted with Apple Mail thread fallback and body", message)
	}
	if got := message.RawHeaders["In-Reply-To"]; got != "<reply@example.test>" {
		t.Fatalf("In-Reply-To = %q, want valid header retained", got)
	}
	if _, ok := message.RawHeaders["Message-ID"]; ok {
		t.Fatalf("RawHeaders = %#v, want malformed Message-ID omitted", message.RawHeaders)
	}
	if result.Metadata.HeaderWarnings == 0 {
		t.Fatalf("HeaderWarnings = 0, want malformed header warning")
	}
}

func TestAppleMailAttachmentParseFailureDoesNotDropBody(t *testing.T) {
	record := appleMailTestRecord(924, "inbox", "attachment-warning", time.Date(2026, 6, 15, 16, 20, 0, 0, time.UTC))
	record.HasAttachmentBinary = true
	record.AttachmentParseError = errors.New("binary:/Users/example/raw-image.png cannot parse inline image")
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{record}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	message := onlyAppleMailTestMessage(t, result.Messages)
	if message.BodyText == "" {
		t.Fatalf("BodyText empty, want body emitted despite attachment parse failure")
	}
	joined := strings.Join(result.AttachmentDiagnostics, " ")
	if joined == "" {
		t.Fatalf("AttachmentDiagnostics empty, want sanitized parse diagnostic")
	}
	for _, forbidden := range []string{"binary:", "/Users/example", "raw-image.png"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("AttachmentDiagnostics = %#v leaked %q", result.AttachmentDiagnostics, forbidden)
		}
	}
}

func TestAppleMailCorruptBodySkipPreservesCursorProgress(t *testing.T) {
	first := appleMailTestRecord(925, "inbox", "before-corrupt", time.Date(2026, 6, 15, 16, 25, 0, 0, time.UTC))
	corrupt := appleMailTestRecord(926, "inbox", "corrupt-last", time.Date(2026, 6, 15, 16, 30, 0, 0, time.UTC))
	corrupt.CorruptBody = true
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos14-sonoma", Messages: []AppleMailRecord{first, corrupt}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got, want := strings.Join(appleMailMessageIDs(result.Messages), ","), "before-corrupt"; got != want {
		t.Fatalf("emitted IDs = %q, want %q", got, want)
	}
	if result.Metadata.Skipped != 1 || result.Metadata.BodyWarnings == 0 {
		t.Fatalf("metadata = %#v, want skipped corrupt body and body warning", result.Metadata)
	}
	if result.CursorProposal.HighestRowID != 926 || result.CursorProposal.TieBreakerMessageID != "corrupt-last" {
		t.Fatalf("CursorProposal = %#v, want cursor progress through skipped corrupt item", result.CursorProposal)
	}
}

func TestAppleMailBodyAndHeaderWarningMetadata(t *testing.T) {
	corrupt := appleMailTestRecord(927, "inbox", "corrupt-body", time.Date(2026, 6, 15, 16, 35, 0, 0, time.UTC))
	corrupt.CorruptBody = true
	malformed := appleMailTestRecord(928, "inbox", "malformed-header", time.Date(2026, 6, 15, 16, 40, 0, 0, time.UTC))
	malformed.MalformedHeaders = true
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store:     AppleMailStore{Layout: "macos15-sequoia", Messages: []AppleMailRecord{corrupt, malformed}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.Metadata.BodyWarnings != 1 || result.Metadata.HeaderWarnings != 1 {
		t.Fatalf("metadata = %#v, want one body warning and one header warning", result.Metadata)
	}
	for _, diagnostic := range result.Diagnostics {
		for _, forbidden := range []string{"corrupt-body", "malformed-header", "Message-ID:", "Bearer ", "PAIR-"} {
			if strings.Contains(diagnostic, forbidden) {
				t.Fatalf("diagnostic %q leaked forbidden value %q", diagnostic, forbidden)
			}
		}
	}
}

func TestAppleMailScanMetadataAggregatesMixedOutcomes(t *testing.T) {
	emitted := appleMailTestRecord(929, "inbox", "emitted", time.Date(2026, 6, 15, 16, 45, 0, 0, time.UTC))
	corrupt := appleMailTestRecord(930, "inbox", "skipped-corrupt", time.Date(2026, 6, 15, 16, 50, 0, 0, time.UTC))
	corrupt.CorruptBody = true
	malformed := appleMailTestRecord(931, "inbox", "emitted-with-header-warning", time.Date(2026, 6, 15, 16, 55, 0, 0, time.UTC))
	malformed.MalformedHeaders = true

	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{
		Store: AppleMailStore{
			Layout:           "macos15-sequoia",
			UnsupportedCount: 2,
			PermissionErrors: 3,
			SchemaErrors:     4,
			Messages:         []AppleMailRecord{emitted, corrupt, malformed},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.Metadata.Scanned != 3 || result.Metadata.Emitted != 2 || result.Metadata.Skipped != 1 {
		t.Fatalf("metadata = %#v, want scanned=3 emitted=2 skipped=1", result.Metadata)
	}
	if result.Metadata.Unsupported != 2 || result.Metadata.PermissionErrors != 3 || result.Metadata.SchemaErrors != 4 {
		t.Fatalf("metadata = %#v, want source error counters preserved", result.Metadata)
	}
	if result.Metadata.BodyWarnings != 1 || result.Metadata.HeaderWarnings != 1 {
		t.Fatalf("metadata = %#v, want body/header warning counts", result.Metadata)
	}
}

func TestAppleMailDiagnosticsAreSanitizedAcrossReaderSurfaces(t *testing.T) {
	forbidden := []string{
		"Customer body secret",
		"Bearer ",
		"raw-token",
		"PAIR-",
		"Message-ID:",
		"References:",
		"In-Reply-To:",
		"Authorization:",
	}
	store := AppleMailStore{
		Layout: "macos15-sequoia",
		Mailboxes: []AppleMailMailbox{
			{ID: "custom", Role: "custom"},
		},
		DiagnosticInputs: []string{
			"Customer body secret should not appear",
			"Authorization: Bearer raw-token",
			"PAIR-SECRET",
			"Message-ID: <privacy@example.test>",
			"References: <a@example.test> <b@example.test>",
			"In-Reply-To: <a@example.test>",
			"schema column missing",
		},
		Messages: []AppleMailRecord{{
			RowID:                932,
			SourceAccount:        "work@example.test",
			SourceMailbox:        "custom",
			SourceMessageID:      "privacy-surface",
			OccurredAt:           time.Date(2026, 6, 15, 17, 0, 0, 0, time.UTC),
			From:                 Address{Email: "external@example.test"},
			To:                   []Address{{Email: "work@example.test"}},
			BodyText:             "Customer body secret should not appear",
			RawHeaders:           map[string]string{"Message-ID": "not an rfc id"},
			HasAttachmentBinary:  true,
			AttachmentParseError: errors.New("binary:/Users/example/raw-image.png Authorization: Bearer raw-token PAIR-SECRET"),
			MalformedHeaders:     true,
		}},
	}

	report, err := AppleMailReader{}.ProbeCompatibility(context.Background(), store)
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	result, err := AppleMailReader{}.Scan(context.Background(), AppleMailScanRequest{Store: store, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	surfaces := append([]string{}, report.Diagnostics...)
	surfaces = append(surfaces, result.Diagnostics...)
	surfaces = append(surfaces, result.AttachmentDiagnostics...)
	if len(surfaces) == 0 {
		t.Fatalf("diagnostic surfaces empty, want compatibility, scan, direction, header, and attachment diagnostics")
	}
	joined := strings.Join(surfaces, "\n")
	for _, value := range forbidden {
		if strings.Contains(joined, value) {
			t.Fatalf("diagnostic surfaces leaked %q in %q", value, joined)
		}
	}
	if !strings.Contains(joined, "schema column missing") {
		t.Fatalf("diagnostic surfaces = %q, want non-sensitive schema detail retained", joined)
	}
}

func appleMailTestRecord(rowID int64, mailbox, sourceMessageID string, occurredAt time.Time) AppleMailRecord {
	return AppleMailRecord{
		RowID:           rowID,
		SourceAccount:   "work@example.test",
		SourceMailbox:   mailbox,
		SourceMessageID: sourceMessageID,
		OccurredAt:      occurredAt,
		Subject:         "subject",
		From:            Address{Email: "customer@example.test"},
		To:              []Address{{Email: "work@example.test"}},
		BodyText:        "body",
	}
}

func onlyAppleMailTestMessage(t *testing.T, messages []Message) Message {
	t.Helper()
	if len(messages) != 1 {
		t.Fatalf("message count = %d, want exactly one: %#v", len(messages), messages)
	}
	return messages[0]
}

func appleMailMessageIDs(messages []Message) []string {
	ids := make([]string, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.SourceMessageID)
	}
	return ids
}

func appleMailMailboxForMessageID(t *testing.T, messages []Message, sourceMessageID string) string {
	t.Helper()
	for _, message := range messages {
		if message.SourceMessageID == sourceMessageID {
			return message.SourceMailbox
		}
	}
	t.Fatalf("source message %q not found in %#v", sourceMessageID, messages)
	return ""
}
