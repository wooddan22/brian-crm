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

func appleMailMessageIDs(messages []Message) []string {
	ids := make([]string, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.SourceMessageID)
	}
	return ids
}
