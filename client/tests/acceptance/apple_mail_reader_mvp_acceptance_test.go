package acceptance

import (
	"context"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
	clientsync "salesdeal/client/internal/sync"
	"salesdeal/client/internal/watermark"
)

const pendingAppleMailReaderMVP = "pending: Apple Mail Reader MVP not yet implemented"

func TestAC1SupportedMailCompatibility(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	for _, layout := range []string{"macos14-sonoma", "macos15-sequoia"} {
		t.Run(layout, func(t *testing.T) {
			report, err := newAppleMailReaderHarness(t).ProbeCompatibility(context.Background(), appleMailStoreFixture{
				Layout: layout,
			})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan {
				t.Fatalf("compatibility = %#v, want supported and eligible", report)
			}
		})
	}
}

func TestAC2UnsupportedMailLayoutDoesNotScanOrAdvanceWatermarks(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	harness := newAppleMailReaderHarness(t)
	store := appleMailStoreFixture{Layout: "unknown-future-mail-schema"}
	report, err := harness.ProbeCompatibility(context.Background(), store)
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	if report.Status != "unsupported_store" || report.EligibleForScan {
		t.Fatalf("compatibility = %#v, want explicit unsupported_store and not eligible", report)
	}

	result, err := harness.Scan(context.Background(), appleMailScanRequest{Store: store})
	if !isRecoverableSourceFailure(err, result) {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable unsupported source failure", result, err)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	harness := newAppleMailReaderHarness(t)
	store := appleMailStoreFixture{Layout: "macos15-sequoia", PermissionDenied: true}
	report, probeErr := harness.ProbeCompatibility(context.Background(), store)
	if !isRecoverablePermissionFailure(probeErr, report) {
		t.Fatalf("ProbeCompatibility() report=%#v error=%v, want recoverable permission failure", report, probeErr)
	}

	result, scanErr := harness.Scan(context.Background(), appleMailScanRequest{Store: store})
	if !isRecoverableSourceFailure(scanErr, result) {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable source-level failure", result, scanErr)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAC4RequiredNormalizedIdentity(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result := mustScanAppleMail(t, appleMailStoreFixture{
		Layout:   "macos14-sonoma",
		Messages: []appleMailMessageFixture{fixtureMessage(101, "work@example.test", "inbox", "apple-row-101")},
	})
	msg := onlyAppleMailMessage(t, result)
	if msg.SourceSystem != "apple_mail" {
		t.Fatalf("SourceSystem = %q, want apple_mail", msg.SourceSystem)
	}
	for name, value := range map[string]string{
		"source_account":     msg.SourceAccount,
		"source_mailbox":     msg.SourceMailbox,
		"source_message_id":  msg.SourceMessageID,
		"client_message_id":  msg.ClientMessageID,
		"source_occurred_at": msg.SourceOccurredAt,
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("%s is empty in emitted message: %#v", name, msg)
		}
	}
}

func TestAC5RequiredMessageContentAndMetadata(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	msgFixture := fixtureMessage(102, "work@example.test", "inbox", "apple-row-102")
	msgFixture.Subject = ""
	msgFixture.To = []localmail.Address{{Email: "customer@example.test"}}
	result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos15-sequoia", Messages: []appleMailMessageFixture{msgFixture}})

	msg := onlyAppleMailMessage(t, result)
	if msg.SourceKind != "email" {
		t.Fatalf("SourceKind = %q, want email", msg.SourceKind)
	}
	if msg.Direction == "" || msg.From.Email == "" || msg.SourceOccurredAt == "" {
		t.Fatalf("message missing direction/from/source time: %#v", msg)
	}
	if msg.Subject != "" {
		t.Fatalf("Subject = %q, want empty default for missing subject", msg.Subject)
	}
	if len(msg.To)+len(msg.CC)+len(msg.BCC) == 0 {
		t.Fatalf("recipients missing: %#v", msg)
	}
	if msg.BodyText == "" && msg.BodyHTML == "" {
		t.Fatalf("BodyText and BodyHTML are both empty: %#v", msg)
	}
}

func TestAC6ThreadingHeaderPreservation(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	msgFixture := fixtureMessage(103, "work@example.test", "inbox", "apple-row-103")
	msgFixture.RawHeaders = map[string]string{
		"Message-ID":   "<message-103@example.test>",
		"In-Reply-To":  "<message-100@example.test>",
		"References":   "<message-099@example.test> <message-100@example.test>",
		"X-Irrelevant": "not required",
	}
	result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos14-sonoma", Messages: []appleMailMessageFixture{msgFixture}})

	got := onlyAppleMailMessage(t, result).RawHeaders
	for _, header := range []string{"Message-ID", "In-Reply-To", "References"} {
		if got[header] != msgFixture.RawHeaders[header] {
			t.Fatalf("RawHeaders[%q] = %q, want %q", header, got[header], msgFixture.RawHeaders[header])
		}
	}
}

func TestAC7MissingOrMalformedThreadingHeadersDoNotBlockMessage(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	for _, tt := range []struct {
		name             string
		headers          map[string]string
		sourceThreadID   string
		wantThreadID     string
		wantRawHeaderLen int
	}{
		{name: "missing headers with Apple Mail thread", sourceThreadID: "apple-thread-55", wantThreadID: "apple-thread-55"},
		{name: "malformed headers no Apple Mail thread", headers: map[string]string{"Message-ID": "not an rfc id"}, wantRawHeaderLen: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			msgFixture := fixtureMessage(104, "work@example.test", "archive", "apple-row-104")
			msgFixture.RawHeaders = tt.headers
			msgFixture.SourceThreadID = tt.sourceThreadID
			result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos15-sequoia", Messages: []appleMailMessageFixture{msgFixture}})

			msg := onlyAppleMailMessage(t, result)
			if msg.SourceMessageID == "" || (msg.BodyText == "" && msg.BodyHTML == "") {
				t.Fatalf("message was not emitted with identity and body: %#v", msg)
			}
			if msg.SourceThreadID != tt.wantThreadID {
				t.Fatalf("SourceThreadID = %q, want %q", msg.SourceThreadID, tt.wantThreadID)
			}
			if len(msg.RawHeaders) != tt.wantRawHeaderLen {
				t.Fatalf("RawHeaders = %#v, want %d usable threading headers", msg.RawHeaders, tt.wantRawHeaderLen)
			}
		})
	}
}

func TestAC8BodyExtractionPriorityUsesPlaintextBeforeHTML(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	msgFixture := fixtureMessage(105, "work@example.test", "inbox", "apple-row-105")
	msgFixture.BodyText = "Plain text wins."
	msgFixture.BodyHTML = "<p>HTML is preserved.</p>"
	result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos14-sonoma", Messages: []appleMailMessageFixture{msgFixture}})

	msg := onlyAppleMailMessage(t, result)
	if msg.BodyText != "Plain text wins." {
		t.Fatalf("BodyText = %q, want plaintext representation", msg.BodyText)
	}
	if msg.BodyHTML != "<p>HTML is preserved.</p>" {
		t.Fatalf("BodyHTML = %q, want available HTML within limits", msg.BodyHTML)
	}
}

func TestAC9HTMLFallbackBodyText(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	msgFixture := fixtureMessage(106, "work@example.test", "inbox", "apple-row-106")
	msgFixture.BodyText = ""
	msgFixture.BodyHTML = "<html><body><p>Hello <strong>customer</strong></p></body></html>"
	result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos15-sequoia", Messages: []appleMailMessageFixture{msgFixture}})

	msg := onlyAppleMailMessage(t, result)
	if !strings.Contains(msg.BodyText, "Hello customer") {
		t.Fatalf("BodyText = %q, want readable text derived from HTML", msg.BodyText)
	}
	if msg.BodyHTML == "" {
		t.Fatalf("BodyHTML empty, want HTML retained when available within limits")
	}
}

func TestAC10AttachmentsOutOfScopeDoNotBlockBodyIngestion(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	msgFixture := fixtureMessage(107, "work@example.test", "inbox", "apple-row-107")
	msgFixture.HasAttachmentBinary = true
	msgFixture.AttachmentParseError = errors.New("cannot parse inline image part")
	result := mustScanAppleMail(t, appleMailStoreFixture{Layout: "macos14-sonoma", Messages: []appleMailMessageFixture{msgFixture}})

	msg := onlyAppleMailMessage(t, result)
	if msg.BodyText == "" {
		t.Fatalf("BodyText empty, want message body ingested despite attachment failure")
	}
	if strings.Contains(strings.Join(result.AttachmentDiagnostics, " "), "binary:") {
		t.Fatalf("attachment diagnostics include binary content: %#v", result.AttachmentDiagnostics)
	}
}

func TestAC11PerMailboxWatermarkFiltering(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	cursorTime := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	cursor := appleMailCursor{
		MailboxID:             "inbox",
		HighestRowID:          200,
		LastSourceTimestamp:   cursorTime,
		TieBreakerMessageID:   "apple-row-200-b",
		IncludesCompoundParts: true,
	}
	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store: appleMailStoreFixture{Layout: "macos15-sequoia", Messages: []appleMailMessageFixture{
			fixtureMessageWithTime(199, "work@example.test", "inbox", "apple-row-199", cursorTime.Add(-time.Minute)),
			fixtureMessageWithTime(200, "work@example.test", "inbox", "apple-row-200-a", cursorTime),
			fixtureMessageWithTime(200, "work@example.test", "inbox", "apple-row-200-c", cursorTime),
			fixtureMessageWithTime(201, "work@example.test", "inbox", "apple-row-201", cursorTime.Add(time.Minute)),
			fixtureMessageWithTime(500, "work@example.test", "sent", "sent-row-500", cursorTime.Add(time.Hour)),
		}},
		Cursor:    &cursor,
		MailboxID: "inbox",
		BatchSize: 100,
	})

	gotIDs := sourceMessageIDs(result.Messages)
	wantIDs := []string{"apple-row-200-c", "apple-row-201"}
	if strings.Join(gotIDs, ",") != strings.Join(wantIDs, ",") {
		t.Fatalf("emitted IDs = %#v, want only mailbox messages after compound cursor %#v", gotIDs, wantIDs)
	}
}

func TestAC12FirstRunLookback(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store: appleMailStoreFixture{Layout: "macos14-sonoma", Now: now, Messages: []appleMailMessageFixture{
			fixtureMessageWithTime(301, "work@example.test", "inbox", "within-window", now.AddDate(0, 0, -7)),
			fixtureMessageWithTime(302, "work@example.test", "inbox", "outside-window", now.AddDate(0, 0, -31)),
		}},
		InitialLookbackDays: 30,
		BatchSize:           100,
	})
	if gotIDs := sourceMessageIDs(result.Messages); strings.Join(gotIDs, ",") != "within-window" {
		t.Fatalf("emitted IDs = %#v, want only locally available messages within lookback", gotIDs)
	}
	if result.InitializedFromBoundary.IsZero() {
		t.Fatalf("InitializedFromBoundary is zero, want progress initialized from first-run boundary")
	}

	tooLarge, err := newAppleMailReaderHarness(t).Scan(context.Background(), appleMailScanRequest{
		Store:               appleMailStoreFixture{Layout: "macos14-sonoma", Now: now},
		InitialLookbackDays: 31,
	})
	if err == nil || tooLarge.WatermarkAdvanced {
		t.Fatalf("lookback > 30 result=%#v error=%v, want rejected without watermark advance", tooLarge, err)
	}
}

func TestAC13ChunkedScanning(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	messages := make([]appleMailMessageFixture, 0, 205)
	for rowID := int64(1); rowID <= 205; rowID++ {
		messages = append(messages, fixtureMessage(rowID, "work@example.test", "inbox", sourceID(rowID)))
	}
	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store:     appleMailStoreFixture{Layout: "macos15-sequoia", Messages: messages},
		BatchSize: 100,
	})
	if len(result.Chunks) != 3 {
		t.Fatalf("chunk count = %d, want 3", len(result.Chunks))
	}
	var flattened []string
	for idx, chunk := range result.Chunks {
		if len(chunk) > 100 {
			t.Fatalf("chunk %d length = %d, want <= 100", idx, len(chunk))
		}
		flattened = append(flattened, sourceMessageIDs(chunk)...)
	}
	if !sort.StringsAreSorted(flattened) {
		t.Fatalf("flattened chunk IDs are not deterministic/sorted: first IDs %#v", flattened[:minInt(len(flattened), 5)])
	}
}

func TestAC14StableScanUpperBound(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store: appleMailStoreFixture{
			Layout: "macos14-sonoma",
			Messages: []appleMailMessageFixture{
				fixtureMessage(401, "work@example.test", "inbox", "before-upper-bound"),
			},
			MessagesAddedDuringScan: []appleMailMessageFixture{
				fixtureMessage(402, "work@example.test", "inbox", "after-upper-bound"),
			},
		},
		BatchSize: 100,
	})
	if result.UpperBoundRowID != 401 {
		t.Fatalf("UpperBoundRowID = %d, want scan-start upper bound 401", result.UpperBoundRowID)
	}
	if gotIDs := strings.Join(sourceMessageIDs(result.Messages), ","); gotIDs != "before-upper-bound" {
		t.Fatalf("emitted IDs = %q, want newer messages left for next run", gotIDs)
	}
}

func TestAC15DirectionInference(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	tests := []struct {
		name       string
		from       string
		mailbox    string
		role       string
		want       string
		wantDiag   bool
		identities []string
	}{
		{name: "sender identity", from: "work@example.test", mailbox: "inbox", role: "inbox", want: "outbound", identities: []string{"work@example.test"}},
		{name: "sender alias", from: "alias@example.test", mailbox: "archive", role: "archive", want: "outbound", identities: []string{"work@example.test", "alias@example.test"}},
		{name: "sent mailbox fallback", from: "other@example.test", mailbox: "sent", role: "sent", want: "outbound"},
		{name: "inbox fallback", from: "customer@example.test", mailbox: "inbox", role: "inbox", want: "inbound"},
		{name: "ambiguous default", from: "unknown@example.test", mailbox: "custom", role: "custom", want: "inbound", wantDiag: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgFixture := fixtureMessage(500, "work@example.test", tt.mailbox, "direction-"+tt.name)
			msgFixture.From = localmail.Address{Email: tt.from}
			result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
				Store: appleMailStoreFixture{
					Layout:    "macos15-sequoia",
					Mailboxes: []appleMailMailboxFixture{{ID: tt.mailbox, Role: tt.role}},
					Messages:  []appleMailMessageFixture{msgFixture},
				},
				AccountIdentities: tt.identities,
				BatchSize:         100,
			})
			if got := onlyAppleMailMessage(t, result).Direction; got != tt.want {
				t.Fatalf("Direction = %q, want %q", got, tt.want)
			}
			hasDiag := len(result.Diagnostics) > 0
			if hasDiag != tt.wantDiag {
				t.Fatalf("Diagnostics = %#v, want presence %v", result.Diagnostics, tt.wantDiag)
			}
			for _, diagnostic := range result.Diagnostics {
				assertNoAppleMailForbiddenDiagnostics(t, diagnostic)
			}
		})
	}
}

func TestAC16MailboxFiltering(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store: appleMailStoreFixture{
			Layout: "macos14-sonoma",
			Mailboxes: []appleMailMailboxFixture{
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
	got := strings.Join(result.ScannedMailboxIDs, ",")
	want := "archive,custom,inbox,sent"
	if got != want {
		t.Fatalf("ScannedMailboxIDs = %q, want %q", got, want)
	}
}

func TestAC17DuplicateMailboxAppearances(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	store := appleMailStoreFixture{Layout: "macos15-sequoia", Messages: []appleMailMessageFixture{
		fixtureMessage(601, "work@example.test", "inbox", "same-source-message"),
		fixtureMessage(602, "work@example.test", "archive", "same-source-message"),
		fixtureMessage(603, "work@example.test", "sent", "different-source-message"),
	}}
	first := mustScanAppleMail(t, store)
	second := mustScanAppleMail(t, store)

	if got := sourceMessageIDs(first.Messages); strings.Join(got, ",") != "different-source-message,same-source-message" {
		t.Fatalf("emitted IDs = %#v, want one per source_account + source_message_id", got)
	}
	firstMailbox := mailboxForSourceID(t, first.Messages, "same-source-message")
	secondMailbox := mailboxForSourceID(t, second.Messages, "same-source-message")
	if firstMailbox == "" || firstMailbox != secondMailbox {
		t.Fatalf("preferred mailbox changed between runs: first=%q second=%q", firstMailbox, secondMailbox)
	}
}

func TestAC18LockedOrBusyDatabaseFailsRecoverablyWithoutWatermarkAdvance(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result, err := newAppleMailReaderHarness(t).Scan(context.Background(), appleMailScanRequest{
		Store: appleMailStoreFixture{Layout: "macos14-sonoma", LockedOrBusy: true},
	})
	if !isRecoverableSourceFailure(err, result) {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable locked/busy failure", result, err)
	}
	if result.RetryAttempts == 0 || result.RetryAttempts > 5 {
		t.Fatalf("RetryAttempts = %d, want bounded nonzero retry count", result.RetryAttempts)
	}
	if result.BusyTimeout <= 0 || result.BusyTimeout > 10*time.Second {
		t.Fatalf("BusyTimeout = %s, want short read-only busy timeout", result.BusyTimeout)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestAC19ReadOnlyLocalAccess(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	trace, err := newAppleMailReaderHarness(t).OpenTrace(context.Background(), appleMailStoreFixture{Layout: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("OpenTrace() error = %v", err)
	}
	if !trace.SQLiteReadOnly || !trace.MessageFilesReadOnly {
		t.Fatalf("access trace = %#v, want read-only SQLite and message file access", trace)
	}
	if len(trace.WriteOperations) != 0 {
		t.Fatalf("WriteOperations = %#v, want no Apple Mail modifications", trace.WriteOperations)
	}
}

func TestAC20PerformanceBoundsUseChunkedPagination(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	messages := make([]appleMailMessageFixture, 0, 1000)
	for rowID := int64(1); rowID <= 1000; rowID++ {
		messages = append(messages, fixtureMessage(rowID, "work@example.test", "inbox", sourceID(rowID)))
	}
	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store:     appleMailStoreFixture{Layout: "macos14-sonoma", Messages: messages},
		BatchSize: 100,
	})
	if result.PeakBufferedMessages > 100 {
		t.Fatalf("PeakBufferedMessages = %d, want bounded by batch size", result.PeakBufferedMessages)
	}
	if result.LoadedFullMailboxBeforeEmit {
		t.Fatalf("LoadedFullMailboxBeforeEmit = true, want streaming/chunked pagination")
	}
}

func TestAC21DataIntegrityDoesNotAdvancePastUnsafeChunkItem(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	tests := []struct {
		name  string
		cloud appleMailCloudOutcome
	}{
		{name: "unsafe item before cursor", cloud: appleMailCloudOutcome{ItemResults: []appleMailItemResult{{SourceMessageID: "m1", Result: "created"}, {SourceMessageID: "m2", Result: "error"}}}},
		{name: "request failure", cloud: appleMailCloudOutcome{RequestErr: errors.New("cloud unavailable")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := newAppleMailReaderHarness(t).RunSyncChunk(context.Background(), appleMailSyncChunkRequest{
				Messages: []localmail.Message{
					{SourceMessageID: "m1"},
					{SourceMessageID: "m2"},
					{SourceMessageID: "m3"},
				},
				PreviousCursor: appleMailCursor{MailboxID: "inbox", HighestRowID: 100, TieBreakerMessageID: "m0"},
				ProposedCursor: appleMailCursor{MailboxID: "inbox", HighestRowID: 103, TieBreakerMessageID: "m3"},
				Cloud:          tt.cloud,
			})
			if errors.Is(err, clientsync.ErrAppleMailSyncNotImplemented) {
				t.Fatalf("RunSyncChunk() error = %v", err)
			}
			if err == nil {
				t.Fatalf("RunSyncChunk() error = nil, want unsafe cloud failure")
			}
			if result.WatermarkAdvanced || result.Cursor.HighestRowID > 100 {
				t.Fatalf("result=%#v, want cursor not advanced past unsafe item", result)
			}
		})
	}
}

func TestAC22ObservabilityMetadataCounts(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result := mustScanAppleMailWithRequest(t, appleMailScanRequest{
		Store: appleMailStoreFixture{
			Layout:           "macos15-sequoia",
			UnsupportedCount: 1,
			PermissionErrors: 1,
			SchemaErrors:     1,
			Messages: []appleMailMessageFixture{
				fixtureMessage(701, "work@example.test", "inbox", "emitted-701"),
				{RowID: 702, SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "skipped-702", CorruptBody: true},
				{RowID: 703, SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "header-warning-703", BodyText: "body", MalformedHeaders: true},
			},
		},
		BatchSize: 100,
	})
	metadata := result.Metadata
	if metadata.Scanned != 3 || metadata.Emitted != 2 || metadata.Skipped != 1 {
		t.Fatalf("metadata counts = %#v, want scanned=3 emitted=2 skipped=1", metadata)
	}
	if metadata.Unsupported != 1 || metadata.PermissionErrors != 1 || metadata.SchemaErrors != 1 {
		t.Fatalf("source error counts = %#v, want unsupported/permission/schema counts", metadata)
	}
	if metadata.BodyWarnings == 0 || metadata.HeaderWarnings == 0 {
		t.Fatalf("parse warning counts = %#v, want body and header warnings", metadata)
	}
}

func TestAC23PrivacySafeDiagnostics(t *testing.T) {
	requireAppleMailReaderMVPAcceptance(t)

	result, err := newAppleMailReaderHarness(t).Scan(context.Background(), appleMailScanRequest{
		Store: appleMailStoreFixture{
			Layout: "macos14-sonoma",
			Messages: []appleMailMessageFixture{{
				RowID:           801,
				SourceAccount:   "work@example.test",
				SourceMailbox:   "inbox",
				SourceMessageID: "privacy-801",
				BodyText:        "Customer body secret should not appear",
				RawHeaders:      map[string]string{"Authorization": "Bearer raw-token", "Message-ID": "<privacy-801@example.test>"},
				CorruptBody:     true,
			}},
			DiagnosticInputs: []string{"PAIR-SECRET", "Bearer raw-token", "Customer body secret should not appear", "Message-ID: <privacy-801@example.test>"},
		},
	})
	if !isRecoverableSourceFailure(err, result) && err != nil {
		t.Fatalf("Scan() result=%#v error=%v, want nil or recoverable failure with diagnostics", result, err)
	}
	for _, diagnostic := range result.Diagnostics {
		assertNoAppleMailForbiddenDiagnostics(t, diagnostic)
	}
}

type appleMailReaderHarness interface {
	ProbeCompatibility(context.Context, appleMailStoreFixture) (appleMailCompatibilityReport, error)
	Scan(context.Context, appleMailScanRequest) (appleMailScanResult, error)
	RunSyncChunk(context.Context, appleMailSyncChunkRequest) (appleMailSyncChunkResult, error)
	OpenTrace(context.Context, appleMailStoreFixture) (appleMailAccessTrace, error)
}

func newAppleMailReaderHarness(t *testing.T) appleMailReaderHarness {
	t.Helper()
	return appleMailReaderScaffoldHarness{
		reader:         localmail.AppleMailReader{},
		watermarkStore: watermark.NewSQLiteStore(t.TempDir()),
	}
}

type appleMailReaderScaffoldHarness struct {
	reader         localmail.AppleMailReader
	watermarkStore watermark.Store
}

func (h appleMailReaderScaffoldHarness) ProbeCompatibility(ctx context.Context, store appleMailStoreFixture) (appleMailCompatibilityReport, error) {
	report, err := h.reader.ProbeCompatibility(ctx, toLocalmailAppleMailStore(store))
	return fromLocalmailCompatibilityReport(report), err
}

func (h appleMailReaderScaffoldHarness) Scan(ctx context.Context, request appleMailScanRequest) (appleMailScanResult, error) {
	result, err := h.reader.Scan(ctx, toLocalmailAppleMailScanRequest(request))
	return fromLocalmailAppleMailScanResult(result), err
}

func (h appleMailReaderScaffoldHarness) RunSyncChunk(ctx context.Context, request appleMailSyncChunkRequest) (appleMailSyncChunkResult, error) {
	result, err := clientsync.RunAppleMailSyncChunk(ctx, clientsync.AppleMailSyncChunkRequest{
		Store:          h.watermarkStore,
		Messages:       request.Messages,
		PreviousCursor: toLocalmailAppleMailCursor(request.PreviousCursor),
		ProposedCursor: toLocalmailAppleMailCursor(request.ProposedCursor),
		Cloud: clientsync.AppleMailCloudOutcome{
			ItemResults: toSyncAppleMailItemResults(request.Cloud.ItemResults),
			RequestErr:  request.Cloud.RequestErr,
		},
	})
	return appleMailSyncChunkResult{
		WatermarkAdvanced: result.WatermarkAdvanced,
		Cursor:            fromLocalmailAppleMailCursor(result.Cursor),
	}, err
}

func (h appleMailReaderScaffoldHarness) OpenTrace(ctx context.Context, store appleMailStoreFixture) (appleMailAccessTrace, error) {
	trace, err := h.reader.OpenTrace(ctx, toLocalmailAppleMailStore(store))
	return appleMailAccessTrace{
		SQLiteReadOnly:       trace.SQLiteReadOnly,
		MessageFilesReadOnly: trace.MessageFilesReadOnly,
		WriteOperations:      trace.WriteOperations,
	}, err
}

type appleMailStoreFixture struct {
	Layout                  string
	Now                     time.Time
	PermissionDenied        bool
	LockedOrBusy            bool
	Mailboxes               []appleMailMailboxFixture
	Messages                []appleMailMessageFixture
	MessagesAddedDuringScan []appleMailMessageFixture
	UnsupportedCount        int
	PermissionErrors        int
	SchemaErrors            int
	DiagnosticInputs        []string
}

type appleMailMailboxFixture struct {
	ID   string
	Role string
}

type appleMailMessageFixture struct {
	RowID                int64
	SourceAccount        string
	SourceMailbox        string
	SourceMessageID      string
	SourceThreadID       string
	OccurredAt           time.Time
	Subject              string
	From                 localmail.Address
	To                   []localmail.Address
	CC                   []localmail.Address
	BCC                  []localmail.Address
	BodyText             string
	BodyHTML             string
	RawHeaders           map[string]string
	HasAttachmentBinary  bool
	AttachmentParseError error
	CorruptBody          bool
	MalformedHeaders     bool
}

type appleMailCompatibilityReport struct {
	Supported       bool
	EligibleForScan bool
	Status          string
	Diagnostics     []string
}

type appleMailScanRequest struct {
	Store               appleMailStoreFixture
	Cursor              *appleMailCursor
	MailboxID           string
	InitialLookbackDays int
	BatchSize           int
	AccountIdentities   []string
}

type appleMailScanResult struct {
	Messages                    []localmail.Message
	Chunks                      [][]localmail.Message
	CursorProposal              appleMailCursor
	WatermarkAdvanced           bool
	Recoverable                 bool
	ErrorKind                   string
	AttachmentDiagnostics       []string
	Diagnostics                 []string
	InitializedFromBoundary     time.Time
	UpperBoundRowID             int64
	RetryAttempts               int
	BusyTimeout                 time.Duration
	ScannedMailboxIDs           []string
	PeakBufferedMessages        int
	LoadedFullMailboxBeforeEmit bool
	Metadata                    appleMailScanMetadata
}

type appleMailScanMetadata struct {
	Scanned          int
	Emitted          int
	Skipped          int
	Unsupported      int
	PermissionErrors int
	SchemaErrors     int
	BodyWarnings     int
	HeaderWarnings   int
}

type appleMailCursor struct {
	MailboxID             string
	HighestRowID          int64
	LastSourceTimestamp   time.Time
	TieBreakerMessageID   string
	IncludesCompoundParts bool
}

type appleMailSyncChunkRequest struct {
	Messages       []localmail.Message
	PreviousCursor appleMailCursor
	ProposedCursor appleMailCursor
	Cloud          appleMailCloudOutcome
}

type appleMailCloudOutcome struct {
	ItemResults []appleMailItemResult
	RequestErr  error
}

type appleMailItemResult struct {
	SourceMessageID string
	Result          string
}

type appleMailSyncChunkResult struct {
	WatermarkAdvanced bool
	Cursor            appleMailCursor
}

type appleMailAccessTrace struct {
	SQLiteReadOnly       bool
	MessageFilesReadOnly bool
	WriteOperations      []string
}

func toLocalmailAppleMailStore(store appleMailStoreFixture) localmail.AppleMailStore {
	return localmail.AppleMailStore{
		Layout:                  store.Layout,
		Now:                     store.Now,
		PermissionDenied:        store.PermissionDenied,
		LockedOrBusy:            store.LockedOrBusy,
		Mailboxes:               toLocalmailAppleMailMailboxes(store.Mailboxes),
		Messages:                toLocalmailAppleMailRecords(store.Messages),
		MessagesAddedDuringScan: toLocalmailAppleMailRecords(store.MessagesAddedDuringScan),
		UnsupportedCount:        store.UnsupportedCount,
		PermissionErrors:        store.PermissionErrors,
		SchemaErrors:            store.SchemaErrors,
		DiagnosticInputs:        store.DiagnosticInputs,
	}
}

func toLocalmailAppleMailMailboxes(mailboxes []appleMailMailboxFixture) []localmail.AppleMailMailbox {
	out := make([]localmail.AppleMailMailbox, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		out = append(out, localmail.AppleMailMailbox{ID: mailbox.ID, Role: mailbox.Role})
	}
	return out
}

func toLocalmailAppleMailRecords(messages []appleMailMessageFixture) []localmail.AppleMailRecord {
	out := make([]localmail.AppleMailRecord, 0, len(messages))
	for _, message := range messages {
		out = append(out, localmail.AppleMailRecord{
			RowID:                message.RowID,
			SourceAccount:        message.SourceAccount,
			SourceMailbox:        message.SourceMailbox,
			SourceMessageID:      message.SourceMessageID,
			SourceThreadID:       message.SourceThreadID,
			OccurredAt:           message.OccurredAt,
			Subject:              message.Subject,
			From:                 message.From,
			To:                   message.To,
			CC:                   message.CC,
			BCC:                  message.BCC,
			BodyText:             message.BodyText,
			BodyHTML:             message.BodyHTML,
			RawHeaders:           message.RawHeaders,
			HasAttachmentBinary:  message.HasAttachmentBinary,
			AttachmentParseError: message.AttachmentParseError,
			CorruptBody:          message.CorruptBody,
			MalformedHeaders:     message.MalformedHeaders,
		})
	}
	return out
}

func toLocalmailAppleMailScanRequest(request appleMailScanRequest) localmail.AppleMailScanRequest {
	var cursor *localmail.AppleMailCursor
	if request.Cursor != nil {
		converted := toLocalmailAppleMailCursor(*request.Cursor)
		cursor = &converted
	}
	return localmail.AppleMailScanRequest{
		Store:               toLocalmailAppleMailStore(request.Store),
		Cursor:              cursor,
		MailboxID:           request.MailboxID,
		InitialLookbackDays: request.InitialLookbackDays,
		BatchSize:           request.BatchSize,
		AccountIdentities:   request.AccountIdentities,
	}
}

func toLocalmailAppleMailCursor(cursor appleMailCursor) localmail.AppleMailCursor {
	return localmail.AppleMailCursor{
		MailboxID:             cursor.MailboxID,
		HighestRowID:          cursor.HighestRowID,
		LastSourceTimestamp:   cursor.LastSourceTimestamp,
		TieBreakerMessageID:   cursor.TieBreakerMessageID,
		IncludesCompoundParts: cursor.IncludesCompoundParts,
	}
}

func fromLocalmailCompatibilityReport(report localmail.AppleMailCompatibilityReport) appleMailCompatibilityReport {
	return appleMailCompatibilityReport{
		Supported:       report.Supported,
		EligibleForScan: report.EligibleForScan,
		Status:          report.Status,
		Diagnostics:     report.Diagnostics,
	}
}

func fromLocalmailAppleMailScanResult(result localmail.AppleMailScanResult) appleMailScanResult {
	return appleMailScanResult{
		Messages:                    result.Messages,
		Chunks:                      result.Chunks,
		CursorProposal:              fromLocalmailAppleMailCursor(result.CursorProposal),
		WatermarkAdvanced:           result.WatermarkAdvanced,
		Recoverable:                 result.Recoverable,
		ErrorKind:                   result.ErrorKind,
		AttachmentDiagnostics:       result.AttachmentDiagnostics,
		Diagnostics:                 result.Diagnostics,
		InitializedFromBoundary:     result.InitializedFromBoundary,
		UpperBoundRowID:             result.UpperBoundRowID,
		RetryAttempts:               result.RetryAttempts,
		BusyTimeout:                 result.BusyTimeout,
		ScannedMailboxIDs:           result.ScannedMailboxIDs,
		PeakBufferedMessages:        result.PeakBufferedMessages,
		LoadedFullMailboxBeforeEmit: result.LoadedFullMailboxBeforeEmit,
		Metadata: appleMailScanMetadata{
			Scanned:          result.Metadata.Scanned,
			Emitted:          result.Metadata.Emitted,
			Skipped:          result.Metadata.Skipped,
			Unsupported:      result.Metadata.Unsupported,
			PermissionErrors: result.Metadata.PermissionErrors,
			SchemaErrors:     result.Metadata.SchemaErrors,
			BodyWarnings:     result.Metadata.BodyWarnings,
			HeaderWarnings:   result.Metadata.HeaderWarnings,
		},
	}
}

func fromLocalmailAppleMailCursor(cursor localmail.AppleMailCursor) appleMailCursor {
	return appleMailCursor{
		MailboxID:             cursor.MailboxID,
		HighestRowID:          cursor.HighestRowID,
		LastSourceTimestamp:   cursor.LastSourceTimestamp,
		TieBreakerMessageID:   cursor.TieBreakerMessageID,
		IncludesCompoundParts: cursor.IncludesCompoundParts,
	}
}

func toSyncAppleMailItemResults(results []appleMailItemResult) []clientsync.AppleMailItemResult {
	out := make([]clientsync.AppleMailItemResult, 0, len(results))
	for _, result := range results {
		out = append(out, clientsync.AppleMailItemResult{
			SourceMessageID: result.SourceMessageID,
			Result:          result.Result,
		})
	}
	return out
}

func requireAppleMailReaderMVPAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("APPLE_MAIL_READER_MVP_ACCEPTANCE") != "1" {
		t.Skip(pendingAppleMailReaderMVP)
	}
}

func mustScanAppleMail(t *testing.T, store appleMailStoreFixture) appleMailScanResult {
	t.Helper()
	return mustScanAppleMailWithRequest(t, appleMailScanRequest{Store: store, BatchSize: 100})
}

func mustScanAppleMailWithRequest(t *testing.T, request appleMailScanRequest) appleMailScanResult {
	t.Helper()
	result, err := newAppleMailReaderHarness(t).Scan(context.Background(), request)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	return result
}

func onlyAppleMailMessage(t *testing.T, result appleMailScanResult) localmail.Message {
	t.Helper()
	if len(result.Messages) != 1 {
		t.Fatalf("message count = %d, want exactly one: %#v", len(result.Messages), result.Messages)
	}
	return result.Messages[0]
}

func fixtureMessage(rowID int64, account, mailbox, sourceMessageID string) appleMailMessageFixture {
	return fixtureMessageWithTime(rowID, account, mailbox, sourceMessageID, time.Date(2026, 6, 15, 10, int(rowID%60), 0, 0, time.UTC))
}

func fixtureMessageWithTime(rowID int64, account, mailbox, sourceMessageID string, occurredAt time.Time) appleMailMessageFixture {
	return appleMailMessageFixture{
		RowID:           rowID,
		SourceAccount:   account,
		SourceMailbox:   mailbox,
		SourceMessageID: sourceMessageID,
		OccurredAt:      occurredAt,
		Subject:         "Fixture subject",
		From:            localmail.Address{Email: "customer@example.test", DisplayName: "Customer"},
		To:              []localmail.Address{{Email: account}},
		BodyText:        "Fixture body",
	}
}

func sourceID(rowID int64) string {
	return "message-" + leftPadInt(rowID, 4)
}

func sourceMessageIDs(messages []localmail.Message) []string {
	ids := make([]string, 0, len(messages))
	for _, msg := range messages {
		ids = append(ids, msg.SourceMessageID)
	}
	sort.Strings(ids)
	return ids
}

func mailboxForSourceID(t *testing.T, messages []localmail.Message, sourceMessageID string) string {
	t.Helper()
	for _, msg := range messages {
		if msg.SourceMessageID == sourceMessageID {
			return msg.SourceMailbox
		}
	}
	t.Fatalf("source message %q not found in %#v", sourceMessageID, messages)
	return ""
}

func isRecoverablePermissionFailure(err error, report appleMailCompatibilityReport) bool {
	return err != nil && (report.Status == "permission_denied" || strings.Contains(err.Error(), "permission"))
}

func isRecoverableSourceFailure(err error, result appleMailScanResult) bool {
	return err != nil && (result.Recoverable || result.ErrorKind == "unsupported_store" || result.ErrorKind == "permission_denied" || result.ErrorKind == "locked_or_busy")
}

func assertNoAppleMailForbiddenDiagnostics(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{
		"Customer body secret",
		"Bearer ",
		"PAIR-",
		"Message-ID:",
		"References:",
		"In-Reply-To:",
	} {
		if strings.Contains(surface, forbidden) {
			t.Fatalf("diagnostic leaked forbidden content %q in %q", forbidden, surface)
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func leftPadInt(value int64, width int) string {
	text := strconv.FormatInt(value, 10)
	for len(text) < width {
		text = "0" + text
	}
	return text
}
