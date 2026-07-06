package acceptance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"salesdeal/client/internal/applemail"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

const pendingRealAppleMailAdapter = "pending: Real Apple Mail Adapter not yet implemented"

func TestRealAppleMailAC1SupportedLayoutDiscovery(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	for _, layout := range []string{"macos14-sonoma", "macos15-sequoia"} {
		t.Run(layout, func(t *testing.T) {
			root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: layout, RequiredCapabilitiesPresent: true})
			report, err := newRealAppleMailAdapterHarness(t).Probe(context.Background(), realAppleMailProbeRequest{Root: root.Path})
			if err != nil {
				t.Fatalf("Probe() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan {
				t.Fatalf("report = %#v, want supported and eligible for scan", report)
			}
		})
	}
}

func TestRealAppleMailAC2UnsupportedLayoutRecovery(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos15-sequoia",
		MissingRequiredCapabilities: []string{"messages.ROWID", "mailboxes.url", "subjects.subject"},
	})
	harness := newRealAppleMailAdapterHarness(t)
	report, probeErr := harness.Probe(context.Background(), realAppleMailProbeRequest{Root: root.Path})
	if !isRealAppleMailRecoverableFailure(probeErr, report.Status, "unsupported_store") {
		t.Fatalf("Probe() report=%#v error=%v, want recoverable unsupported_store", report, probeErr)
	}

	scan, scanErr := harness.Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if !isRealAppleMailRecoverableScanFailure(scanErr, scan, "unsupported_store") {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable unsupported_store", scan, scanErr)
	}
	if len(scan.Store.Messages) != 0 || scan.WatermarkAdvanced {
		t.Fatalf("Scan() emitted=%d watermarkAdvanced=%v, want no messages and no progress", len(scan.Store.Messages), scan.WatermarkAdvanced)
	}
}

func TestRealAppleMailAC3RuntimeSchemaSelectionUsesCapabilitiesNotFolderNames(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	tests := []struct {
		name       string
		folders    []string
		capability string
		want       string
		supported  bool
	}{
		{name: "sonoma schema in sequoia folder", folders: []string{"V10"}, capability: "macos14-sonoma", want: "macos14-sonoma", supported: true},
		{name: "sequoia schema in sonoma folder", folders: []string{"V9"}, capability: "macos15-sequoia", want: "macos15-sequoia", supported: true},
		{name: "future folder without capabilities", folders: []string{"V11"}, capability: "unknown-future", want: "", supported: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
				Layout:                      tt.capability,
				VersionFolders:              tt.folders,
				RequiredCapabilitiesPresent: tt.supported,
			})
			report, err := newRealAppleMailAdapterHarness(t).Probe(context.Background(), realAppleMailProbeRequest{Root: root.Path})
			if tt.supported && err != nil {
				t.Fatalf("Probe() error = %v", err)
			}
			if report.Supported != tt.supported {
				t.Fatalf("Supported = %v, want %v; report=%#v err=%v", report.Supported, tt.supported, report, err)
			}
			if report.SchemaDetector != tt.want {
				t.Fatalf("SchemaDetector = %q, want %q from runtime capabilities, not folders %#v", report.SchemaDetector, tt.want, tt.folders)
			}
		})
	}
}

func TestRealAppleMailAC4ReadOnlySourceAccess(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos15-sequoia",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(101, "work@example.test", "inbox", "local-101"),
		},
	})
	before := snapshotRealAppleMailFiles(t, root.Path)
	result, err := newRealAppleMailAdapterHarness(t).Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !result.AccessTrace.SQLiteReadOnly || !result.AccessTrace.MessageFilesReadOnly {
		t.Fatalf("AccessTrace = %#v, want read-only SQLite and message-file access", result.AccessTrace)
	}
	assertRealAppleMailFilesUnchanged(t, before, snapshotRealAppleMailFiles(t, root.Path))
}

func TestRealAppleMailAC5RealAdapterFixtureScan(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos14-sonoma",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(201, "work@example.test", "inbox", "local-201"),
			realAppleMailFixtureMessage(202, "work@example.test", "sent", "local-202"),
		},
	})
	result := mustScanRealAppleMailThroughReader(t, root.Path)
	if len(result.Messages) != 2 {
		t.Fatalf("Messages = %#v, want two normalized Apple Mail messages from fixture", result.Messages)
	}
	for _, msg := range result.Messages {
		if msg.SourceSystem != "apple_mail" || msg.SourceKind != "email" || msg.SourceMessageID == "" {
			t.Fatalf("message = %#v, want bounded normalized Apple Mail output", msg)
		}
	}
}

func TestRealAppleMailAC6MessageIdentityPreservation(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	occurredAt := time.Date(2026, 6, 20, 15, 30, 0, 0, time.UTC)
	message := realAppleMailFixtureMessage(301, "work@example.test", "inbox", "stable-local-301")
	message.SourceThreadID = "thread-301"
	message.Subject = "Identity check"
	message.OccurredAt = occurredAt
	message.From = localmail.Address{Email: "customer@example.test", DisplayName: "Customer"}
	message.To = []localmail.Address{{Email: "work@example.test"}}
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{message}})
	result := mustScanRealAppleMailAdapter(t, root.Path)

	record := onlyRealAppleMailRecord(t, result.Store)
	for name, value := range map[string]string{
		"source_account":     record.SourceAccount,
		"source_mailbox":     record.SourceMailbox,
		"source_message_id":  record.SourceMessageID,
		"subject":            record.Subject,
		"from":               record.From.Email,
		"source_thread_id":   record.SourceThreadID,
		"occurred_at_string": record.OccurredAt.Format(time.RFC3339),
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("%s is empty in record: %#v", name, record)
		}
	}
	if !record.OccurredAt.Equal(occurredAt) || len(record.To) == 0 {
		t.Fatalf("record = %#v, want occurred-at and participants preserved", record)
	}
}

func TestRealAppleMailAC7StableSourceAccountFallback(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	first := realAppleMailFixtureMessage(401, "", "inbox", "local-401")
	first.AccountMetadataKey = "mail-account-row-77"
	second := first
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos14-sonoma", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{first}})
	harness := newRealAppleMailAdapterHarness(t)
	firstScan, err := harness.Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if err != nil {
		t.Fatalf("first Scan() error = %v", err)
	}
	root = newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos14-sonoma", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{second}})
	secondScan, err := harness.Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if err != nil {
		t.Fatalf("second Scan() error = %v", err)
	}

	firstAccount := onlyRealAppleMailRecord(t, firstScan.Store).SourceAccount
	secondAccount := onlyRealAppleMailRecord(t, secondScan.Store).SourceAccount
	if firstAccount == "" || firstAccount != secondAccount || strings.Contains(firstAccount, "@") {
		t.Fatalf("fallback accounts first=%q second=%q, want stable opaque metadata key", firstAccount, secondAccount)
	}
	for _, diagnostic := range append(firstScan.Diagnostics, secondScan.Diagnostics...) {
		assertNoRealAppleMailForbiddenDiagnostics(t, diagnostic)
	}
}

func TestRealAppleMailAC8SourceMessageIDSelection(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	message := realAppleMailFixtureMessage(501, "work@example.test", "inbox", "apple-local-501")
	message.RawHeaders = map[string]string{"Message-ID": "<rfc-501@example.test>"}
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{message}})
	record := onlyRealAppleMailRecord(t, mustScanRealAppleMailAdapter(t, root.Path).Store)
	if record.SourceMessageID != "apple-local-501" {
		t.Fatalf("SourceMessageID = %q, want Apple Mail stable local identifier", record.SourceMessageID)
	}
	if record.SourceMessageID == record.RawHeaders["Message-ID"] {
		t.Fatalf("SourceMessageID used RFC Message-ID: %#v", record)
	}
	if record.RawHeaders["Message-ID"] != "<rfc-501@example.test>" {
		t.Fatalf("RawHeaders = %#v, want RFC Message-ID preserved only in headers", record.RawHeaders)
	}
}

func TestRealAppleMailAC9ThreadingHeaderPreservation(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	tests := []struct {
		name       string
		headers    map[string]string
		wantEmit   bool
		wantHeader bool
	}{
		{name: "valid threading", headers: map[string]string{
			"Message-ID":  "<m601@example.test>",
			"In-Reply-To": "<m600@example.test>",
			"References":  "<m599@example.test> <m600@example.test>",
		}, wantEmit: true, wantHeader: true},
		{name: "malformed threading", headers: map[string]string{
			"Message-ID":  "not an rfc message id",
			"In-Reply-To": "<<broken>>",
		}, wantEmit: true, wantHeader: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message := realAppleMailFixtureMessage(601, "work@example.test", "inbox", "local-601-"+tt.name)
			message.RawHeaders = tt.headers
			root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos14-sonoma", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{message}})
			record := onlyRealAppleMailRecord(t, mustScanRealAppleMailAdapter(t, root.Path).Store)
			if tt.wantEmit && record.SourceMessageID == "" {
				t.Fatalf("record not emitted: %#v", record)
			}
			for _, header := range []string{"Message-ID", "In-Reply-To", "References"} {
				if tt.wantHeader && tt.headers[header] != "" && record.RawHeaders[header] != tt.headers[header] {
					t.Fatalf("RawHeaders[%q] = %q, want %q", header, record.RawHeaders[header], tt.headers[header])
				}
			}
		})
	}
}

func TestRealAppleMailAC10BodyExtractionPriority(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	message := realAppleMailFixtureMessage(701, "work@example.test", "inbox", "local-701")
	message.BodyText = "Plaintext body wins."
	message.BodyHTML = "<p>HTML body is retained.</p>"
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{message}})
	record := onlyRealAppleMailRecord(t, mustScanRealAppleMailAdapter(t, root.Path).Store)
	if record.BodyText != "Plaintext body wins." {
		t.Fatalf("BodyText = %q, want plaintext preferred", record.BodyText)
	}
	if record.BodyHTML != "<p>HTML body is retained.</p>" {
		t.Fatalf("BodyHTML = %q, want available HTML retained within limits", record.BodyHTML)
	}
}

func TestRealAppleMailAC11HTMLBodyFallback(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	message := realAppleMailFixtureMessage(801, "work@example.test", "inbox", "local-801")
	message.BodyText = ""
	message.BodyHTML = "<html><body><p>Hello <strong>customer</strong></p></body></html>"
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos14-sonoma", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{message}})
	result := mustScanRealAppleMailThroughReader(t, root.Path)
	got := onlyRealAppleMailMessage(t, result.Messages)
	if !strings.Contains(got.BodyText, "Hello customer") {
		t.Fatalf("BodyText = %q, want readable text derived from HTML", got.BodyText)
	}
}

func TestRealAppleMailAC12MailboxAppearancePreservation(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos15-sequoia",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(901, "work@example.test", "inbox", "same-local-901"),
			realAppleMailFixtureMessage(902, "work@example.test", "archive", "same-local-901"),
		},
	})
	store := mustScanRealAppleMailAdapter(t, root.Path).Store
	if len(store.Messages) != 2 {
		t.Fatalf("adapter records = %#v, want every mailbox appearance preserved", store.Messages)
	}
	gotMailboxes := realAppleMailRecordMailboxes(store.Messages)
	if !reflect.DeepEqual(gotMailboxes, []string{"archive", "inbox"}) {
		t.Fatalf("mailboxes = %#v, want archive and inbox appearances before reader dedupe", gotMailboxes)
	}
}

func TestRealAppleMailAC13DefaultMailboxScope(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos14-sonoma",
		RequiredCapabilitiesPresent: true,
		Mailboxes: []localmail.AppleMailMailbox{
			{ID: "inbox", Role: "inbox"},
			{ID: "sent", Role: "sent"},
			{ID: "archive", Role: "archive"},
			{ID: "custom", Role: "custom"},
			{ID: "trash", Role: "trash"},
			{ID: "junk", Role: "junk"},
			{ID: "spam", Role: "spam"},
			{ID: "drafts", Role: "drafts"},
		},
	})
	result := mustScanRealAppleMailAdapter(t, root.Path)
	if got, want := result.ScannedMailboxIDs, []string{"archive", "custom", "inbox", "sent"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ScannedMailboxIDs = %#v, want %#v", got, want)
	}
}

func TestRealAppleMailAC14MessageLocalFailureHandling(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	good := realAppleMailFixtureMessage(1001, "work@example.test", "inbox", "local-1001")
	missing := realAppleMailFixtureMessage(1002, "work@example.test", "inbox", "local-1002")
	missing.MessageFileMissing = true
	corrupt := realAppleMailFixtureMessage(1003, "work@example.test", "inbox", "local-1003")
	corrupt.CorruptBody = true
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{good, missing, corrupt}})
	result := mustScanRealAppleMailAdapter(t, root.Path)
	if len(result.Store.Messages) != 1 || result.Metadata.Skipped != 2 {
		t.Fatalf("result=%#v, want one emitted record and two item-level skips", result)
	}
	if result.CursorProposal.HighestRowID < 1003 {
		t.Fatalf("CursorProposal = %#v, want advancement past deterministic message-local failures", result.CursorProposal)
	}
	for _, diagnostic := range result.Diagnostics {
		assertNoRealAppleMailForbiddenDiagnostics(t, diagnostic)
	}
}

func TestRealAppleMailAC15SystemicFailureHandling(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	tests := []struct {
		name string
		root realAppleMailFixture
		want string
	}{
		{name: "permission denied", root: realAppleMailFixture{Layout: "macos14-sonoma", PermissionDenied: true}, want: "permission_denied"},
		{name: "locked busy", root: realAppleMailFixture{Layout: "macos15-sequoia", LockedOrBusy: true}, want: "locked_or_busy"},
		{name: "unsupported", root: realAppleMailFixture{Layout: "unknown", RequiredCapabilitiesPresent: false}, want: "unsupported_store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRealAppleMailFixtureRoot(t, tt.root)
			result, err := newRealAppleMailAdapterHarness(t).Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
			if !isRealAppleMailRecoverableScanFailure(err, result, tt.want) {
				t.Fatalf("Scan() result=%#v error=%v, want recoverable %s", result, err, tt.want)
			}
			if result.WatermarkAdvanced {
				t.Fatalf("WatermarkAdvanced = true, want false for systemic failure")
			}
		})
	}
}

func TestRealAppleMailAC16StrictLocalOperation(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	missingBody := realAppleMailFixtureMessage(1101, "work@example.test", "inbox", "local-1101")
	missingBody.BodyText = ""
	missingBody.BodyHTML = ""
	missingBody.BodyNotLocal = true
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos14-sonoma", RequiredCapabilitiesPresent: true, Messages: []realAppleMailMessageFixture{missingBody}})
	result := mustScanRealAppleMailAdapter(t, root.Path)
	if result.AccessTrace.AppleMailAutomationInvoked || result.AccessTrace.NetworkFetches > 0 || len(result.AccessTrace.WriteOperations) > 0 {
		t.Fatalf("AccessTrace = %#v, want strictly local read-only operation", result.AccessTrace)
	}
	if len(result.Store.Messages) != 0 {
		t.Fatalf("records = %#v, want cloud-only/evicted local body skipped instead of fetched", result.Store.Messages)
	}
}

func TestRealAppleMailAC17RootOverrideForFixtures(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	defaultRoot := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos14-sonoma",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(1201, "default@example.test", "inbox", "default-root-message"),
		},
	})
	overrideRoot := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos15-sequoia",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(1202, "override@example.test", "inbox", "override-root-message"),
		},
	})
	result, err := newRealAppleMailAdapterHarness(t).DiscoverAndScan(context.Background(), realAppleMailDiscoverRequest{
		DefaultRoot:  defaultRoot.Path,
		OverrideRoot: overrideRoot.Path,
		BatchSize:    100,
	})
	if err != nil {
		t.Fatalf("DiscoverAndScan() error = %v", err)
	}
	gotIDs := realAppleMailRecordSourceIDs(result.Store.Messages)
	if !reflect.DeepEqual(gotIDs, []string{"override-root-message"}) {
		t.Fatalf("SourceMessageIDs = %#v, want only explicit override root", gotIDs)
	}
	if strings.HasPrefix(result.VisitedRoot, defaultRoot.Path) {
		t.Fatalf("VisitedRoot = %q, want override root only", result.VisitedRoot)
	}
}

func TestRealAppleMailAC18PerChunkCursorProposals(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	messages := make([]realAppleMailMessageFixture, 0, 205)
	for rowID := int64(1); rowID <= 205; rowID++ {
		messages = append(messages, realAppleMailFixtureMessage(rowID, "work@example.test", "inbox", "local-"+strconv.FormatInt(rowID, 10)))
	}
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: messages})
	result := mustScanRealAppleMailAdapter(t, root.Path)
	if len(result.Chunks) != 3 || len(result.ChunkCursorProposals) != 3 {
		t.Fatalf("chunks=%d proposals=%d, want three chunks and one proposal per chunk", len(result.Chunks), len(result.ChunkCursorProposals))
	}
	for idx, chunk := range result.Chunks {
		if len(chunk.Records) > 100 {
			t.Fatalf("chunk %d has %d records, want <= 100", idx, len(chunk.Records))
		}
		last := chunk.Records[len(chunk.Records)-1]
		proposal := result.ChunkCursorProposals[idx]
		if proposal.HighestRowID != last.RowID || proposal.TieBreakerMessageID != last.SourceMessageID {
			t.Fatalf("chunk %d proposal=%#v, want cursor based on last record %#v", idx, proposal, last)
		}
	}
}

func TestRealAppleMailAC19SafeWatermarkAdvancement(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	for _, outcome := range []string{"created", "duplicate", "quarantined_safe"} {
		t.Run(outcome, func(t *testing.T) {
			result, err := newRealAppleMailAdapterHarness(t).RunSyncChunk(context.Background(), realAppleMailSyncChunkRequest{
				Messages:       []localmail.Message{{SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "safe-1"}},
				PreviousCursor: realAppleMailCursor{MailboxID: "inbox", HighestRowID: 1, LastSourceTimestamp: time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC), TieBreakerMessageID: "safe-0", IncludesCompoundParts: true},
				ProposedCursor: realAppleMailCursor{MailboxID: "inbox", HighestRowID: 2, LastSourceTimestamp: time.Date(2026, 6, 20, 12, 1, 0, 0, time.UTC), TieBreakerMessageID: "safe-1", IncludesCompoundParts: true},
				Cloud:          realAppleMailCloudOutcome{ItemResults: []realAppleMailItemResult{{SourceMessageID: "safe-1", Result: outcome}}},
			})
			if err != nil {
				t.Fatalf("RunSyncChunk() error = %v", err)
			}
			if !result.WatermarkAdvanced || result.Cursor.TieBreakerMessageID != "safe-1" {
				t.Fatalf("result=%#v, want durable cursor advanced to safe chunk proposal", result)
			}
		})
	}
}

func TestRealAppleMailAC20UnsafeOutcomeDoesNotAdvance(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	tests := []struct {
		name  string
		cloud realAppleMailCloudOutcome
	}{
		{name: "request failure", cloud: realAppleMailCloudOutcome{RequestErr: errors.New("api unavailable")}},
		{name: "unsafe item", cloud: realAppleMailCloudOutcome{ItemResults: []realAppleMailItemResult{{SourceMessageID: "unsafe-1", Result: "error"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := newRealAppleMailAdapterHarness(t).RunSyncChunk(context.Background(), realAppleMailSyncChunkRequest{
				Messages:       []localmail.Message{{SourceAccount: "work@example.test", SourceMailbox: "inbox", SourceMessageID: "unsafe-1"}},
				PreviousCursor: realAppleMailCursor{MailboxID: "inbox", HighestRowID: 10, LastSourceTimestamp: time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC), TieBreakerMessageID: "unsafe-0", IncludesCompoundParts: true},
				ProposedCursor: realAppleMailCursor{MailboxID: "inbox", HighestRowID: 11, LastSourceTimestamp: time.Date(2026, 6, 20, 12, 1, 0, 0, time.UTC), TieBreakerMessageID: "unsafe-1", IncludesCompoundParts: true},
				Cloud:          tt.cloud,
			})
			if err == nil {
				t.Fatalf("RunSyncChunk() error = nil, want unsafe outcome error")
			}
			if result.WatermarkAdvanced || result.Cursor.TieBreakerMessageID != "unsafe-0" {
				t.Fatalf("result=%#v, want cursor left at previous position", result)
			}
		})
	}
}

func TestRealAppleMailAC21PrivacySafeDiagnostics(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	message := realAppleMailFixtureMessage(1301, "work@example.test", "inbox", "privacy-1301")
	message.BodyText = "Customer body secret should not appear"
	message.RawHeaders = map[string]string{"Authorization": "Bearer raw-token", "Message-ID": "<privacy-1301@example.test>"}
	message.CorruptBody = true
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos14-sonoma",
		RequiredCapabilitiesPresent: true,
		Messages:                    []realAppleMailMessageFixture{message},
		DiagnosticInputs:            []string{rootPathLeakSentinel(), "Customer body secret should not appear", "Message-ID: <privacy-1301@example.test>", "Bearer raw-token", "PAIR-SECRET"},
	})
	result, err := newRealAppleMailAdapterHarness(t).Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if err != nil && !result.Recoverable {
		t.Fatalf("Scan() result=%#v error=%v, want nil or recoverable diagnostic outcome", result, err)
	}
	if len(result.Diagnostics) == 0 {
		t.Fatalf("Diagnostics is empty, want sanitized diagnostic evidence")
	}
	for _, diagnostic := range result.Diagnostics {
		assertNoRealAppleMailForbiddenDiagnostics(t, diagnostic)
		if !strings.Contains(diagnostic, "layout") && !strings.Contains(diagnostic, "schema") && !strings.Contains(diagnostic, "count") && !strings.HasPrefix(diagnostic, "[redacted-") && diagnostic != "" {
			t.Fatalf("diagnostic = %q, want coarse layout/schema/count facts only", diagnostic)
		}
	}
}

func TestRealAppleMailAC22BoundedMemoryAndPagination(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	messages := make([]realAppleMailMessageFixture, 0, 1000)
	for rowID := int64(1); rowID <= 1000; rowID++ {
		messages = append(messages, realAppleMailFixtureMessage(rowID, "work@example.test", "inbox", "page-"+strconv.FormatInt(rowID, 10)))
	}
	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{Layout: "macos15-sequoia", RequiredCapabilitiesPresent: true, Messages: messages})
	result, err := newRealAppleMailAdapterHarness(t).Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.PeakBufferedMessages > 100 || result.LoadedFullMailboxBeforeEmit {
		t.Fatalf("PeakBufferedMessages=%d LoadedFullMailboxBeforeEmit=%v, want bounded streaming pagination", result.PeakBufferedMessages, result.LoadedFullMailboxBeforeEmit)
	}
	for idx, chunk := range result.Chunks {
		if len(chunk.Records) > 100 {
			t.Fatalf("chunk %d size = %d, want <= 100", idx, len(chunk.Records))
		}
	}
}

func TestRealAppleMailAC23NoSourceFileModification(t *testing.T) {
	requireRealAppleMailAdapterAcceptance(t)

	root := newRealAppleMailFixtureRoot(t, realAppleMailFixture{
		Layout:                      "macos14-sonoma",
		RequiredCapabilitiesPresent: true,
		Messages: []realAppleMailMessageFixture{
			realAppleMailFixtureMessage(1401, "work@example.test", "inbox", "local-1401"),
		},
	})
	before := snapshotRealAppleMailFiles(t, root.Path)
	harness := newRealAppleMailAdapterHarness(t)
	if _, err := harness.Probe(context.Background(), realAppleMailProbeRequest{Root: root.Path}); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if _, err := harness.Scan(context.Background(), realAppleMailScanRequest{Root: root.Path, BatchSize: 100}); err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	assertRealAppleMailFilesUnchanged(t, before, snapshotRealAppleMailFiles(t, root.Path))
}

type realAppleMailAdapterHarness interface {
	Probe(context.Context, realAppleMailProbeRequest) (realAppleMailProbeReport, error)
	Scan(context.Context, realAppleMailScanRequest) (realAppleMailScanResult, error)
	DiscoverAndScan(context.Context, realAppleMailDiscoverRequest) (realAppleMailScanResult, error)
	RunSyncChunk(context.Context, realAppleMailSyncChunkRequest) (realAppleMailSyncChunkResult, error)
}

func newRealAppleMailAdapterHarness(t *testing.T) realAppleMailAdapterHarness {
	t.Helper()
	return applemail.NewAdapter(watermark.NewSQLiteStore(t.TempDir()))
}

type realAppleMailFixtureRoot struct {
	Path string
}

type realAppleMailFixture struct {
	Layout                      string
	VersionFolders              []string
	RequiredCapabilitiesPresent bool
	MissingRequiredCapabilities []string
	PermissionDenied            bool
	LockedOrBusy                bool
	Mailboxes                   []localmail.AppleMailMailbox
	Messages                    []realAppleMailMessageFixture
	DiagnosticInputs            []string
}

type realAppleMailMessageFixture struct {
	RowID              int64
	SourceAccount      string
	AccountMetadataKey string
	SourceMailbox      string
	SourceMessageID    string
	SourceThreadID     string
	OccurredAt         time.Time
	Subject            string
	From               localmail.Address
	To                 []localmail.Address
	CC                 []localmail.Address
	BCC                []localmail.Address
	BodyText           string
	BodyHTML           string
	RawHeaders         map[string]string
	MessageFileMissing bool
	BodyNotLocal       bool
	CorruptBody        bool
}

type realAppleMailProbeRequest = applemail.ProbeRequest
type realAppleMailProbeReport = applemail.ProbeReport
type realAppleMailScanRequest = applemail.ScanRequest
type realAppleMailDiscoverRequest = applemail.DiscoverRequest
type realAppleMailScanResult = applemail.ScanResult
type realAppleMailRecordChunk = applemail.RecordChunk
type realAppleMailAccessTrace = applemail.AccessTrace
type realAppleMailScanMetadata = applemail.ScanMetadata
type realAppleMailCursor = localmail.AppleMailCursor
type realAppleMailSyncChunkRequest = applemail.SyncChunkRequest
type realAppleMailCloudOutcome = applemail.CloudOutcome
type realAppleMailItemResult = applemail.ItemResult
type realAppleMailSyncChunkResult = applemail.SyncChunkResult

func requireRealAppleMailAdapterAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("REAL_APPLE_MAIL_ADAPTER_ACCEPTANCE") != "1" {
		t.Skip(pendingRealAppleMailAdapter)
	}
}

func mustScanRealAppleMailAdapter(t *testing.T, root string) realAppleMailScanResult {
	t.Helper()
	result, err := newRealAppleMailAdapterHarness(t).Scan(context.Background(), realAppleMailScanRequest{Root: root, BatchSize: 100})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	return result
}

func mustScanRealAppleMailThroughReader(t *testing.T, root string) realAppleMailScanResult {
	t.Helper()
	result := mustScanRealAppleMailAdapter(t, root)
	readerResult, err := localmail.AppleMailReader{}.Scan(context.Background(), localmail.AppleMailScanRequest{
		Store:     result.Store,
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("AppleMailReader.Scan() error = %v", err)
	}
	result.Messages = readerResult.Messages
	return result
}

func newRealAppleMailFixtureRoot(t *testing.T, fixture realAppleMailFixture) realAppleMailFixtureRoot {
	t.Helper()
	root := t.TempDir()
	versionFolders := fixture.VersionFolders
	if len(versionFolders) == 0 {
		versionFolders = []string{"V10"}
	}
	for _, folder := range versionFolders {
		path := filepath.Join(root, folder)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", path, err)
		}
	}
	createRealAppleMailFixtureSQLite(t, filepath.Join(root, "Envelope Index.sqlite"), fixture)
	files := map[string]string{
		filepath.Join(root, "Envelope Index.sqlite-shm"): "sidecar shm\n",
		filepath.Join(root, "Envelope Index.sqlite-wal"): "sidecar wal\n",
		filepath.Join(root, "fixture.capabilities"):      strings.Join(fixture.MissingRequiredCapabilities, "\n"),
	}
	for _, message := range fixture.Messages {
		if message.MessageFileMissing {
			continue
		}
		messagePath := filepath.Join(root, "Messages", message.SourceMailbox, message.SourceMessageID+".emlx")
		if message.CorruptBody {
			files[messagePath] = "99\nshort"
			continue
		}
		files[messagePath] = message.BodyText + "\n" + message.BodyHTML
	}
	for path, contents := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", path, err)
		}
	}
	return realAppleMailFixtureRoot{Path: root}
}

func createRealAppleMailFixtureSQLite(t *testing.T, path string, fixture realAppleMailFixture) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open(%q) error = %v", path, err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE apple_mail_fixture_layout (layout TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_missing_capabilities (capability TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_source_failures (kind TEXT NOT NULL)`,
		`CREATE TABLE apple_mail_diagnostic_inputs (diagnostic TEXT NOT NULL)`,
		`CREATE TABLE mailboxes (ROWID INTEGER PRIMARY KEY, mailbox_id TEXT NOT NULL, url TEXT NOT NULL, role TEXT)`,
		`CREATE TABLE subjects (ROWID INTEGER PRIMARY KEY, subject TEXT)`,
		`CREATE TABLE messages (
			ROWID INTEGER PRIMARY KEY,
			source_account TEXT,
			account_metadata_key TEXT,
			mailbox_id TEXT NOT NULL,
			source_message_id TEXT,
			source_thread_id TEXT,
			date_sent TEXT,
			subject_id INTEGER,
			sender_email TEXT,
			sender_name TEXT,
			to_addresses_json TEXT,
			cc_addresses_json TEXT,
			bcc_addresses_json TEXT,
			raw_headers_json TEXT
		)`,
	} {
		mustRealAppleMailFixtureExec(t, db, statement)
	}
	mustRealAppleMailFixtureExec(t, db, `INSERT INTO apple_mail_fixture_layout (layout) VALUES (?)`, fixture.Layout)
	for _, missing := range fixture.MissingRequiredCapabilities {
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO apple_mail_missing_capabilities (capability) VALUES (?)`, missing)
	}
	for _, diagnostic := range fixture.DiagnosticInputs {
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO apple_mail_diagnostic_inputs (diagnostic) VALUES (?)`, diagnostic)
	}
	switch {
	case fixture.PermissionDenied:
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO apple_mail_source_failures (kind) VALUES (?)`, localmail.AppleMailStatusPermissionDenied)
	case fixture.LockedOrBusy:
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO apple_mail_source_failures (kind) VALUES (?)`, localmail.AppleMailStatusLockedOrBusy)
	}
	for idx, mailbox := range realAppleMailFixtureMailboxes(fixture) {
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO mailboxes (ROWID, mailbox_id, url, role) VALUES (?, ?, ?, ?)`, idx+1, mailbox.ID, "x-apple-mail://"+mailbox.ID, mailbox.Role)
	}
	for _, message := range fixture.Messages {
		subjectID := message.RowID
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO subjects (ROWID, subject) VALUES (?, ?)`, subjectID, message.Subject)
		mustRealAppleMailFixtureExec(t, db, `INSERT INTO messages (
			ROWID, source_account, account_metadata_key, mailbox_id, source_message_id,
			source_thread_id, date_sent, subject_id, sender_email, sender_name,
			to_addresses_json, cc_addresses_json, bcc_addresses_json, raw_headers_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			message.RowID,
			message.SourceAccount,
			message.AccountMetadataKey,
			message.SourceMailbox,
			message.SourceMessageID,
			message.SourceThreadID,
			message.OccurredAt.UTC().Format(time.RFC3339Nano),
			subjectID,
			message.From.Email,
			message.From.DisplayName,
			mustRealAppleMailFixtureJSON(t, message.To),
			mustRealAppleMailFixtureJSON(t, message.CC),
			mustRealAppleMailFixtureJSON(t, message.BCC),
			mustRealAppleMailFixtureJSON(t, message.RawHeaders),
		)
	}
}

func realAppleMailFixtureMailboxes(fixture realAppleMailFixture) []localmail.AppleMailMailbox {
	if len(fixture.Mailboxes) > 0 {
		return fixture.Mailboxes
	}
	seen := map[string]struct{}{}
	mailboxes := []localmail.AppleMailMailbox{}
	for _, message := range fixture.Messages {
		id := strings.TrimSpace(message.SourceMailbox)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		mailboxes = append(mailboxes, localmail.AppleMailMailbox{ID: id, Role: id})
	}
	sort.Slice(mailboxes, func(i, j int) bool {
		return mailboxes[i].ID < mailboxes[j].ID
	})
	return mailboxes
}

func mustRealAppleMailFixtureExec(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatalf("Exec(%q) error = %v", statement, err)
	}
}

func mustRealAppleMailFixtureJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return string(encoded)
}

func realAppleMailFixtureMessage(rowID int64, account, mailbox, sourceMessageID string) realAppleMailMessageFixture {
	return realAppleMailMessageFixture{
		RowID:           rowID,
		SourceAccount:   account,
		SourceMailbox:   mailbox,
		SourceMessageID: sourceMessageID,
		OccurredAt:      time.Date(2026, 6, 20, 12, 0, 0, int(rowID), time.UTC),
		Subject:         "Fixture message " + sourceMessageID,
		From:            localmail.Address{Email: "customer@example.test"},
		To:              []localmail.Address{{Email: account}},
		BodyText:        "Body for " + sourceMessageID,
		RawHeaders:      map[string]string{"Message-ID": "<" + sourceMessageID + "@example.test>"},
	}
}

type realAppleMailFileSnapshot map[string]realAppleMailFileState

type realAppleMailFileState struct {
	SHA256  [32]byte
	ModTime time.Time
	Size    int64
}

func snapshotRealAppleMailFiles(t *testing.T, root string) realAppleMailFileSnapshot {
	t.Helper()
	snapshot := realAppleMailFileSnapshot{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		snapshot[rel] = realAppleMailFileState{
			SHA256:  sha256.Sum256(contents),
			ModTime: info.ModTime(),
			Size:    info.Size(),
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %q error = %v", root, err)
	}
	return snapshot
}

func assertRealAppleMailFilesUnchanged(t *testing.T, before, after realAppleMailFileSnapshot) {
	t.Helper()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("source files changed\nbefore=%#v\nafter=%#v", before, after)
	}
}

func onlyRealAppleMailRecord(t *testing.T, store localmail.AppleMailStore) localmail.AppleMailRecord {
	t.Helper()
	if len(store.Messages) != 1 {
		t.Fatalf("record count = %d, want 1: %#v", len(store.Messages), store.Messages)
	}
	return store.Messages[0]
}

func onlyRealAppleMailMessage(t *testing.T, messages []localmail.Message) localmail.Message {
	t.Helper()
	if len(messages) != 1 {
		t.Fatalf("message count = %d, want 1: %#v", len(messages), messages)
	}
	return messages[0]
}

func realAppleMailRecordMailboxes(records []localmail.AppleMailRecord) []string {
	out := make([]string, 0, len(records))
	for _, record := range records {
		out = append(out, record.SourceMailbox)
	}
	sort.Strings(out)
	return out
}

func realAppleMailRecordSourceIDs(records []localmail.AppleMailRecord) []string {
	out := make([]string, 0, len(records))
	for _, record := range records {
		out = append(out, record.SourceMessageID)
	}
	sort.Strings(out)
	return out
}

func isRealAppleMailRecoverableFailure(err error, status, want string) bool {
	return status == want && (err == nil || !errors.Is(err, applemail.ErrNotImplemented))
}

func isRealAppleMailRecoverableScanFailure(err error, result realAppleMailScanResult, want string) bool {
	return err != nil && result.Recoverable && result.ErrorKind == want
}

func assertNoRealAppleMailForbiddenDiagnostics(t *testing.T, diagnostic string) {
	t.Helper()
	for _, forbidden := range []string{
		"/Users/",
		"/Library/Mail",
		rootPathLeakSentinel(),
		"Customer body secret should not appear",
		"Message-ID:",
		"Authorization:",
		"Bearer raw-token",
		"PAIR-SECRET",
	} {
		if strings.Contains(diagnostic, forbidden) {
			t.Fatalf("diagnostic %q contains forbidden %q", diagnostic, forbidden)
		}
	}
}

func rootPathLeakSentinel() string {
	return "/Users/example/Library/Mail/V10/Envelope Index.sqlite"
}
