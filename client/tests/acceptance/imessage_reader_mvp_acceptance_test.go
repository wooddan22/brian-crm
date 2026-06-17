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

const pendingIMessageReaderMVP = "pending: iMessage Reader MVP not yet implemented"

func TestIMessageAC1CompatibleMessagesDatabase(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	for _, layout := range []string{"macos14-sonoma-messages", "macos15-sequoia-messages"} {
		t.Run(layout, func(t *testing.T) {
			report, err := newIMessageReaderHarness(t).ProbeCompatibility(context.Background(), imessageStoreFixture{
				Layout: layout,
			})
			if err != nil {
				t.Fatalf("ProbeCompatibility() error = %v", err)
			}
			if !report.Supported || !report.EligibleForScan {
				t.Fatalf("compatibility = %#v, want supported and eligible for scan", report)
			}
		})
	}
}

func TestIMessageAC2UnsupportedSchemaDoesNotScanOrAdvanceWatermark(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	harness := newIMessageReaderHarness(t)
	store := imessageStoreFixture{
		Layout:          "missing-required-message-joins",
		MissingRequired: []string{"message.guid", "message.date", "message.is_from_me", "chat_message_join"},
	}
	report, err := harness.ProbeCompatibility(context.Background(), store)
	if err != nil {
		t.Fatalf("ProbeCompatibility() error = %v", err)
	}
	if report.Status != "unsupported_schema" || report.EligibleForScan {
		t.Fatalf("compatibility = %#v, want unsupported_schema and not eligible", report)
	}

	result, scanErr := harness.Scan(context.Background(), imessageScanRequest{Store: store})
	if !isRecoverableIMessageSourceFailure(scanErr, result) {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable unsupported source failure", result, scanErr)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestIMessageAC3FullDiskAccessMissingFailsRecoverablyWithoutWatermarkAdvance(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	harness := newIMessageReaderHarness(t)
	store := imessageStoreFixture{Layout: "macos15-sequoia-messages", PermissionDenied: true}
	report, probeErr := harness.ProbeCompatibility(context.Background(), store)
	if !isRecoverableIMessagePermissionFailure(probeErr, report) {
		t.Fatalf("ProbeCompatibility() report=%#v error=%v, want recoverable permission failure", report, probeErr)
	}

	result, scanErr := harness.Scan(context.Background(), imessageScanRequest{Store: store})
	if !isRecoverableIMessageSourceFailure(scanErr, result) {
		t.Fatalf("Scan() result=%#v error=%v, want recoverable source-level failure", result, scanErr)
	}
	if result.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false")
	}
}

func TestIMessageAC4RequiredDedupeIdentityUsesGUID(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(101, "imsg-guid-101", "chat-direct")
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	if comm.SourceMessageID != "imsg-guid-101" {
		t.Fatalf("SourceMessageID = %q, want message GUID", comm.SourceMessageID)
	}
	if comm.SourceMessageID == strconv.FormatInt(record.RowID, 10) {
		t.Fatalf("SourceMessageID fell back to ROWID %d", record.RowID)
	}
}

func TestIMessageAC5MissingGUIDIsSkippedAndNeverUsesROWID(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(102, "", "chat-direct")
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want missing-GUID row skipped/quarantined", result.Communications)
	}
	if result.Metadata.MissingGUID != 1 {
		t.Fatalf("MissingGUID count = %d, want 1", result.Metadata.MissingGUID)
	}
	for _, diagnostic := range result.Diagnostics {
		if strings.Contains(diagnostic, strconv.FormatInt(record.RowID, 10)) && strings.Contains(diagnostic, "source_message_id") {
			t.Fatalf("diagnostic suggests ROWID as source_message_id: %q", diagnostic)
		}
	}
}

func TestIMessageAC6EditedMessageRevisionGetsDeterministicIdentity(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(103, "imsg-guid-103", "chat-direct")
	record.EditMarker = "2026-06-15T10:45:00Z"
	record.PreviouslySynced = true
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	if comm.SourceMessageID != "imsg-guid-103#edit:2026-06-15T10:45:00Z" {
		t.Fatalf("SourceMessageID = %q, want deterministic edit revision identity", comm.SourceMessageID)
	}
	if result.Metadata.EditRevisions != 1 {
		t.Fatalf("EditRevisions = %d, want 1", result.Metadata.EditRevisions)
	}
}

func TestIMessageAC7ChangedTextWithoutEditMarkerDoesNotInventRevision(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(104, "imsg-guid-104", "chat-direct")
	record.PreviouslySynced = true
	record.ChangedTextWithoutEditMarker = true
	record.BodyText = "Changed text with no reliable source edit marker"
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want previously synced GUID suppressed without reliable edit marker", result.Communications)
	}
	if result.Metadata.EditRevisions != 0 {
		t.Fatalf("EditRevisions = %d, want no invented revisions", result.Metadata.EditRevisions)
	}
}

func TestIMessageAC8RequiredTimestampIsUTCAndRFC3339(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	occurredAt := time.Date(2026, 6, 15, 17, 30, 0, 0, time.FixedZone("MDT", -6*60*60))
	record := imessageFixtureRecordWithTime(105, "imsg-guid-105", "chat-direct", occurredAt)
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	got := onlyIMessageCommunication(t, result).SourceOccurredAt
	parsed, err := time.Parse(time.RFC3339, got)
	if err != nil {
		t.Fatalf("SourceOccurredAt = %q, want RFC3339 UTC timestamp: %v", got, err)
	}
	if parsed.Location() != time.UTC || got != occurredAt.UTC().Format(time.RFC3339) {
		t.Fatalf("SourceOccurredAt = %q, want UTC %q", got, occurredAt.UTC().Format(time.RFC3339))
	}
}

func TestIMessageAC9InvalidTimestampIsSkipped(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	for _, tt := range []struct {
		name string
		mut  func(*imessageRecordFixture)
	}{
		{name: "missing", mut: func(r *imessageRecordFixture) { r.OccurredAt = time.Time{} }},
		{name: "zero source date", mut: func(r *imessageRecordFixture) { r.RawDate = "0" }},
		{name: "unparseable", mut: func(r *imessageRecordFixture) { r.RawDate = "not-a-messages-date" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := imessageFixtureRecord(106, "imsg-guid-106-"+tt.name, "chat-direct")
			tt.mut(&record)
			result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})
			if len(result.Communications) != 0 {
				t.Fatalf("communications = %#v, want invalid timestamp row skipped/quarantined", result.Communications)
			}
			if result.Metadata.InvalidTimestamp != 1 {
				t.Fatalf("InvalidTimestamp = %d, want 1", result.Metadata.InvalidTimestamp)
			}
		})
	}
}

func TestIMessageAC10DirectionInferenceFromIsFromMe(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	for _, tt := range []struct {
		name     string
		isFromMe bool
		want     string
	}{
		{name: "outbound", isFromMe: true, want: "outbound"},
		{name: "inbound", isFromMe: false, want: "inbound"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := imessageFixtureRecord(107, "imsg-guid-107-"+tt.name, "chat-direct")
			record.IsFromMe = boolPtr(tt.isFromMe)
			result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})
			if got := onlyIMessageCommunication(t, result).Direction; got != tt.want {
				t.Fatalf("Direction = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIMessageAC11MissingDirectionIsSkipped(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(108, "imsg-guid-108", "chat-direct")
	record.IsFromMe = nil
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want missing direction skipped/quarantined", result.Communications)
	}
	if result.Metadata.InvalidDirection != 1 {
		t.Fatalf("InvalidDirection = %d, want 1", result.Metadata.InvalidDirection)
	}
}

func TestIMessageAC12TextMessageNormalization(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(109, "imsg-guid-109", "chat-direct")
	record.SourceAccount = "user@icloud.example"
	record.ParticipantHandles = []string{"+15551230000", "user@icloud.example"}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	for name, value := range map[string]string{
		"source_system":      comm.SourceSystem,
		"source_kind":        comm.SourceKind,
		"source_account":     comm.SourceAccount,
		"source_chat_id":     comm.SourceChatID,
		"source_message_id":  comm.SourceMessageID,
		"direction":          comm.Direction,
		"source_occurred_at": comm.SourceOccurredAt,
		"body_text":          comm.BodyText,
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("%s is empty in emitted communication: %#v", name, comm)
		}
	}
	if comm.SourceSystem != "imessage" || comm.SourceKind != "imessage" {
		t.Fatalf("source system/kind = %q/%q, want imessage/imessage", comm.SourceSystem, comm.SourceKind)
	}
	if got := sortedStrings(comm.ParticipantHandles); strings.Join(got, ",") != "+15551230000,user@icloud.example" {
		t.Fatalf("ParticipantHandles = %#v, want normalized available handles", comm.ParticipantHandles)
	}
}

func TestIMessageAC13AttachmentOnlyMessagesEmitMetadataOnlyCommunication(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(110, "imsg-guid-110", "chat-direct")
	record.BodyText = ""
	record.Attachments = []imessageAttachmentFixture{{
		AttachmentID:   "attachment-guid-110",
		Filename:       "proposal.pdf",
		MIMEType:       "application/pdf",
		ByteSize:       12000,
		TransferState:  "complete",
		LocalPath:      "/Users/person/Library/Messages/Attachments/proposal.pdf",
		BinaryContents: "%PDF raw bytes",
	}}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	if comm.BodyText != "" {
		t.Fatalf("BodyText = %q, want empty for attachment-only communication", comm.BodyText)
	}
	if len(comm.AttachmentMetadata) != 1 {
		t.Fatalf("AttachmentMetadata = %#v, want one metadata-only attachment", comm.AttachmentMetadata)
	}
	if result.Metadata.AttachmentOnly != 1 {
		t.Fatalf("AttachmentOnly = %d, want 1", result.Metadata.AttachmentOnly)
	}
}

func TestIMessageAC14EmptyNonCommunicationRowsAreSkippedWithSanitizedObservability(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(111, "imsg-guid-111", "chat-direct")
	record.BodyText = ""
	record.Attachments = nil
	result := mustScanIMessage(t, imessageStoreFixture{
		Layout:           "macos14-sonoma-messages",
		Records:          []imessageRecordFixture{record},
		DiagnosticInputs: []string{"empty row secret body"},
	})

	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want empty non-communication skipped", result.Communications)
	}
	if result.Metadata.SkippedEmpty != 1 {
		t.Fatalf("SkippedEmpty = %d, want 1", result.Metadata.SkippedEmpty)
	}
	for _, diagnostic := range result.Diagnostics {
		assertNoIMessageForbiddenDiagnostics(t, diagnostic)
	}
}

func TestIMessageAC15AttachmentMetadataLimits(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(112, "imsg-guid-112", "chat-direct")
	record.Attachments = []imessageAttachmentFixture{{
		AttachmentID:   "attachment-row-112",
		Filename:       "/Users/person/Library/Messages/Attachments/quote image.png",
		MIMEType:       "image/png",
		UTI:            "public.png",
		ByteSize:       4096,
		TransferState:  "complete",
		LocalPath:      "/Users/person/Library/Messages/Attachments/quote image.png",
		BinaryContents: "raw png bytes",
	}}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	meta := onlyIMessageAttachmentMetadata(t, onlyIMessageCommunication(t, result))
	if meta.AttachmentID != "attachment-row-112" || meta.FilenameBase != "quote image.png" || meta.MIMEType != "image/png" || meta.UTI != "public.png" || meta.ByteSize != 4096 || meta.TransferState != "complete" {
		t.Fatalf("AttachmentMetadata = %#v, want only lightweight structural metadata", meta)
	}
}

func TestIMessageAC16AttachmentPayloadExcludesBinaryContentAndLocalPaths(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(113, "imsg-guid-113", "chat-direct")
	record.Attachments = []imessageAttachmentFixture{{
		AttachmentID:   "attachment-guid-113",
		Filename:       "contract.docx",
		LocalPath:      "/Users/person/Library/Messages/Attachments/secret/contract.docx",
		BinaryContents: "docx binary content",
	}}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	for _, surface := range []string{comm.BodyText, strings.Join(comm.LocalAttachmentPaths, " "), strings.Join(comm.BinaryAttachmentContents, " ")} {
		if strings.Contains(surface, "/Users/person/Library/Messages/Attachments") || strings.Contains(surface, "docx binary content") {
			t.Fatalf("emitted communication leaked attachment path or content: %#v", comm)
		}
	}
}

func TestIMessageAC17GroupChatIncludesSourceChatIDAndCompleteParticipantSet(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(114, "imsg-guid-114", "chat-group")
	record.ChatKind = "group"
	record.ParticipantHandles = []string{"+15550000001", "+15550000002", "user@icloud.example"}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	if comm.SourceChatID != "chat-group" {
		t.Fatalf("SourceChatID = %q, want group chat id", comm.SourceChatID)
	}
	got := strings.Join(sortedStrings(comm.ParticipantHandles), ",")
	want := "+15550000001,+15550000002,user@icloud.example"
	if got != want {
		t.Fatalf("ParticipantHandles = %q, want %q", got, want)
	}
}

func TestIMessageAC18OneOnOneChatIncludesSameNormalizedFields(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	record := imessageFixtureRecord(115, "imsg-guid-115", "chat-direct")
	record.ChatKind = "direct"
	record.ParticipantHandles = []string{"+15550000003", "user@icloud.example"}
	result := mustScanIMessage(t, imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: []imessageRecordFixture{record}})

	comm := onlyIMessageCommunication(t, result)
	if comm.SourceChatID != "chat-direct" || comm.Direction == "" || comm.SourceOccurredAt == "" || comm.SourceAccount == "" {
		t.Fatalf("one-on-one normalized communication missing required fields: %#v", comm)
	}
	if got := strings.Join(sortedStrings(comm.ParticipantHandles), ","); got != "+15550000003,user@icloud.example" {
		t.Fatalf("ParticipantHandles = %q, want available one-on-one handles", got)
	}
}

func TestIMessageAC19GlobalWatermarkFilteringUsesCompoundCursor(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	cursorTime := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	cursor := imessageReaderCursor{
		HighestRowID:        200,
		LastSourceTimestamp: cursorTime,
		TieBreakerIdentity:  "imsg-guid-200-b",
	}
	result := mustScanIMessageWithRequest(t, imessageScanRequest{
		Store: imessageStoreFixture{Layout: "macos15-sequoia-messages", Records: []imessageRecordFixture{
			imessageFixtureRecordWithTime(199, "imsg-guid-199", "chat-direct", cursorTime.Add(-time.Minute)),
			imessageFixtureRecordWithTime(200, "imsg-guid-200-a", "chat-direct", cursorTime),
			imessageFixtureRecordWithTime(200, "imsg-guid-200-c", "chat-direct", cursorTime),
			imessageFixtureRecordWithTime(201, "imsg-guid-201", "chat-direct", cursorTime.Add(time.Minute)),
		}},
		Cursor:    &cursor,
		BatchSize: 100,
	})
	gotIDs := imessageSourceIDs(result.Communications)
	wantIDs := []string{"imsg-guid-200-c", "imsg-guid-201"}
	if strings.Join(gotIDs, ",") != strings.Join(wantIDs, ",") {
		t.Fatalf("emitted IDs = %#v, want only records after compound cursor %#v", gotIDs, wantIDs)
	}
}

func TestIMessageAC20FirstRunLookbackCapsAtThirtyDays(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	result := mustScanIMessageWithRequest(t, imessageScanRequest{
		Store: imessageStoreFixture{Layout: "macos14-sonoma-messages", Now: now, Records: []imessageRecordFixture{
			imessageFixtureRecordWithTime(301, "within-lookback", "chat-direct", now.AddDate(0, 0, -7)),
			imessageFixtureRecordWithTime(302, "outside-lookback", "chat-direct", now.AddDate(0, 0, -31)),
		}},
		InitialLookbackDays: 30,
		BatchSize:           100,
	})
	if gotIDs := imessageSourceIDs(result.Communications); strings.Join(gotIDs, ",") != "within-lookback" {
		t.Fatalf("emitted IDs = %#v, want only locally available messages within lookback", gotIDs)
	}
	if result.InitializedFromBoundary.IsZero() {
		t.Fatalf("InitializedFromBoundary is zero, want first-run boundary recorded")
	}

	tooLarge, err := newIMessageReaderHarness(t).Scan(context.Background(), imessageScanRequest{
		Store:               imessageStoreFixture{Layout: "macos14-sonoma-messages", Now: now},
		InitialLookbackDays: 31,
	})
	if err == nil || tooLarge.WatermarkAdvanced {
		t.Fatalf("lookback > 30 result=%#v error=%v, want rejected without watermark advance", tooLarge, err)
	}
}

func TestIMessageAC21ReadOnlyMessagesDatabaseAccess(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	trace, err := newIMessageReaderHarness(t).OpenTrace(context.Background(), imessageStoreFixture{Layout: "macos15-sequoia-messages"})
	if err != nil {
		t.Fatalf("OpenTrace() error = %v", err)
	}
	if !trace.SQLiteReadOnly {
		t.Fatalf("SQLiteReadOnly = false, want read-only SQLite access")
	}
	if len(trace.WriteOperations) != 0 {
		t.Fatalf("WriteOperations = %#v, want no Messages database modifications", trace.WriteOperations)
	}
}

func TestIMessageAC22BoundedScanningUsesDeterministicChunks(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	records := make([]imessageRecordFixture, 0, 205)
	for rowID := int64(1); rowID <= 205; rowID++ {
		records = append(records, imessageFixtureRecord(rowID, imessageSourceID(rowID), "chat-direct"))
	}
	result := mustScanIMessageWithRequest(t, imessageScanRequest{
		Store:     imessageStoreFixture{Layout: "macos14-sonoma-messages", Records: records},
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
		flattened = append(flattened, imessageSourceIDs(chunk)...)
	}
	if !sort.StringsAreSorted(flattened) {
		t.Fatalf("flattened chunk IDs are not deterministic/sorted: first IDs %#v", flattened[:minInt(len(flattened), 5)])
	}
	if result.PeakBufferedMessages > 100 || result.LoadedFullDatabaseBeforeEmit {
		t.Fatalf("scan buffering peak=%d loadedFull=%v, want bounded by batch size", result.PeakBufferedMessages, result.LoadedFullDatabaseBeforeEmit)
	}
}

func TestIMessageAC23WatermarkDoesNotAdvancePastUnsafeChunkItem(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	for _, tt := range []struct {
		name  string
		cloud imessageCloudOutcome
	}{
		{name: "unsafe item before cursor", cloud: imessageCloudOutcome{ItemResults: []imessageItemResult{{SourceMessageID: "m1", Result: "created"}, {SourceMessageID: "m2", Result: "error"}}}},
		{name: "request failure", cloud: imessageCloudOutcome{RequestErr: errors.New("cloud unavailable")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result, err := newIMessageReaderHarness(t).RunSyncChunk(context.Background(), imessageSyncChunkRequest{
				Communications: []imessageCommunication{
					{SourceMessageID: "m1"},
					{SourceMessageID: "m2"},
					{SourceMessageID: "m3"},
				},
				PreviousCursor: imessageReaderCursor{HighestRowID: 100, TieBreakerIdentity: "m0"},
				ProposedCursor: imessageReaderCursor{HighestRowID: 103, TieBreakerIdentity: "m3"},
				Cloud:          tt.cloud,
			})
			if errors.Is(err, clientsync.ErrIMessageSyncNotImplemented) {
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

func TestIMessageAC24PrivacySafeDiagnostics(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	result, err := newIMessageReaderHarness(t).Scan(context.Background(), imessageScanRequest{
		Store: imessageStoreFixture{
			Layout: "macos15-sequoia-messages",
			Records: []imessageRecordFixture{{
				RowID:              401,
				GUID:               "privacy-guid-401",
				ChatID:             "chat-privacy",
				OccurredAt:         time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC),
				IsFromMe:           boolPtr(false),
				BodyText:           "Customer iMessage secret should not appear",
				ParticipantHandles: []string{"+15551239999"},
				Attachments: []imessageAttachmentFixture{{
					AttachmentID:   "privacy-attachment",
					LocalPath:      "/Users/person/Library/Messages/Attachments/secret.png",
					BinaryContents: "raw attachment bytes",
				}},
			}},
			DiagnosticInputs: []string{
				"Customer iMessage secret should not appear",
				"/Users/person/Library/Messages/Attachments/secret.png",
				"Bearer raw-token",
				"PAIR-SECRET",
				"unrelated chat.db content",
			},
		},
	})
	if !isRecoverableIMessageSourceFailure(err, result) && err != nil {
		t.Fatalf("Scan() result=%#v error=%v, want nil or recoverable failure with diagnostics", result, err)
	}
	for _, diagnostic := range result.Diagnostics {
		assertNoIMessageForbiddenDiagnostics(t, diagnostic)
	}

	syncResult, syncErr := newIMessageReaderHarness(t).RunSyncChunk(context.Background(), imessageSyncChunkRequest{
		Communications: []imessageCommunication{{SourceMessageID: "privacy-guid-401", SourceAccount: "local-device:imessage"}},
		PreviousCursor: imessageReaderCursor{HighestRowID: 400, TieBreakerIdentity: "privacy-guid-400"},
		ProposedCursor: imessageReaderCursor{HighestRowID: 401, TieBreakerIdentity: "privacy-guid-401"},
		Cloud: imessageCloudOutcome{
			RequestErr: errors.New("Customer iMessage secret should not appear /Users/person/Library/Messages/Attachments/secret.png Bearer raw-token PAIR-SECRET unrelated chat.db content"),
		},
	})
	if syncErr == nil {
		t.Fatalf("RunSyncChunk() error = nil, want unsafe sync failure")
	}
	if syncResult.WatermarkAdvanced {
		t.Fatalf("sync WatermarkAdvanced = true, want false")
	}
	assertNoIMessageForbiddenDiagnostics(t, syncErr.Error())
}

func TestIMessageAC25ObservabilityMetadataCounts(t *testing.T) {
	requireIMessageReaderMVPAcceptance(t)

	invalidDirection := imessageFixtureRecord(501, "missing-direction", "chat-direct")
	invalidDirection.IsFromMe = nil
	invalidTimestamp := imessageFixtureRecord(502, "invalid-timestamp", "chat-direct")
	invalidTimestamp.RawDate = "not-a-date"
	missingGUID := imessageFixtureRecord(503, "", "chat-direct")
	empty := imessageFixtureRecord(504, "empty", "chat-direct")
	empty.BodyText = ""
	attachmentOnly := imessageFixtureRecord(505, "attachment-only", "chat-direct")
	attachmentOnly.BodyText = ""
	attachmentOnly.Attachments = []imessageAttachmentFixture{{AttachmentID: "attachment-only-505", Filename: "image.png"}}
	editRevision := imessageFixtureRecord(506, "edited-guid", "chat-direct")
	editRevision.PreviouslySynced = true
	editRevision.EditMarker = "2"
	emitted := imessageFixtureRecord(507, "emitted-guid", "chat-direct")

	result := mustScanIMessage(t, imessageStoreFixture{
		Layout:           "macos15-sequoia-messages",
		UnsupportedCount: 1,
		PermissionErrors: 1,
		Records:          []imessageRecordFixture{invalidDirection, invalidTimestamp, missingGUID, empty, attachmentOnly, editRevision, emitted},
	})
	metadata := result.Metadata
	if metadata.Scanned != 7 || metadata.Emitted != 3 {
		t.Fatalf("metadata counts = %#v, want scanned=7 emitted=3", metadata)
	}
	if metadata.SkippedEmpty != 1 || metadata.MissingGUID != 1 || metadata.InvalidTimestamp != 1 || metadata.InvalidDirection != 1 {
		t.Fatalf("skip counts = %#v, want empty/missing GUID/invalid timestamp/invalid direction counts", metadata)
	}
	if metadata.AttachmentOnly != 1 || metadata.EditRevisions != 1 || metadata.UnsupportedSchema != 1 || metadata.PermissionErrors != 1 {
		t.Fatalf("event counts = %#v, want attachment/edit/schema/permission counts", metadata)
	}
}

type imessageReaderHarness interface {
	ProbeCompatibility(context.Context, imessageStoreFixture) (imessageCompatibilityReport, error)
	Scan(context.Context, imessageScanRequest) (imessageScanResult, error)
	RunSyncChunk(context.Context, imessageSyncChunkRequest) (imessageSyncChunkResult, error)
	OpenTrace(context.Context, imessageStoreFixture) (imessageAccessTrace, error)
}

func newIMessageReaderHarness(t *testing.T) imessageReaderHarness {
	t.Helper()
	return imessageReaderScaffoldHarness{
		reader:         localmail.IMessageReader{},
		watermarkStore: watermark.NewSQLiteStore(t.TempDir()),
	}
}

type imessageReaderScaffoldHarness struct {
	reader         localmail.IMessageReader
	watermarkStore watermark.Store
}

func (h imessageReaderScaffoldHarness) ProbeCompatibility(ctx context.Context, store imessageStoreFixture) (imessageCompatibilityReport, error) {
	return h.reader.ProbeCompatibility(ctx, store)
}

func (h imessageReaderScaffoldHarness) Scan(ctx context.Context, request imessageScanRequest) (imessageScanResult, error) {
	return h.reader.Scan(ctx, request)
}

func (h imessageReaderScaffoldHarness) RunSyncChunk(ctx context.Context, request imessageSyncChunkRequest) (imessageSyncChunkResult, error) {
	request.Store = h.watermarkStore
	return clientsync.RunIMessageSyncChunk(ctx, request)
}

func (h imessageReaderScaffoldHarness) OpenTrace(ctx context.Context, store imessageStoreFixture) (imessageAccessTrace, error) {
	return h.reader.OpenTrace(ctx, store)
}

type imessageStoreFixture = localmail.IMessageStore
type imessageRecordFixture = localmail.IMessageRecord
type imessageAttachmentFixture = localmail.IMessageAttachment
type imessageCompatibilityReport = localmail.IMessageCompatibilityReport
type imessageScanRequest = localmail.IMessageScanRequest
type imessageScanResult = localmail.IMessageScanResult
type imessageScanMetadata = localmail.IMessageScanMetadata
type imessageCommunication = localmail.IMessageCommunication
type imessageAttachmentMetadata = localmail.IMessageAttachmentMetadata
type imessageReaderCursor = localmail.IMessageCursor
type imessageAccessTrace = localmail.IMessageAccessTrace
type imessageSyncChunkRequest = clientsync.IMessageSyncChunkRequest
type imessageCloudOutcome = clientsync.IMessageCloudOutcome
type imessageItemResult = clientsync.IMessageItemResult
type imessageSyncChunkResult = clientsync.IMessageSyncChunkResult

func requireIMessageReaderMVPAcceptance(t *testing.T) {
	t.Helper()
	if os.Getenv("IMESSAGE_READER_MVP_ACCEPTANCE") != "1" {
		t.Skip(pendingIMessageReaderMVP)
	}
}

func mustScanIMessage(t *testing.T, store imessageStoreFixture) imessageScanResult {
	t.Helper()
	return mustScanIMessageWithRequest(t, imessageScanRequest{Store: store, BatchSize: 100})
}

func mustScanIMessageWithRequest(t *testing.T, request imessageScanRequest) imessageScanResult {
	t.Helper()
	result, err := newIMessageReaderHarness(t).Scan(context.Background(), request)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	return result
}

func onlyIMessageCommunication(t *testing.T, result imessageScanResult) imessageCommunication {
	t.Helper()
	if len(result.Communications) != 1 {
		t.Fatalf("communication count = %d, want exactly one: %#v", len(result.Communications), result.Communications)
	}
	return result.Communications[0]
}

func onlyIMessageAttachmentMetadata(t *testing.T, comm imessageCommunication) imessageAttachmentMetadata {
	t.Helper()
	if len(comm.AttachmentMetadata) != 1 {
		t.Fatalf("AttachmentMetadata count = %d, want exactly one: %#v", len(comm.AttachmentMetadata), comm.AttachmentMetadata)
	}
	return comm.AttachmentMetadata[0]
}

func imessageFixtureRecord(rowID int64, guid, chatID string) imessageRecordFixture {
	return imessageFixtureRecordWithTime(rowID, guid, chatID, time.Date(2026, 6, 15, 10, int(rowID%60), 0, 0, time.UTC))
}

func imessageFixtureRecordWithTime(rowID int64, guid, chatID string, occurredAt time.Time) imessageRecordFixture {
	return imessageRecordFixture{
		RowID:              rowID,
		GUID:               guid,
		OccurredAt:         occurredAt,
		IsFromMe:           boolPtr(false),
		ChatID:             chatID,
		ChatKind:           "direct",
		ParticipantHandles: []string{"+15551230000", "user@icloud.example"},
		SourceAccount:      "user@icloud.example",
		BodyText:           "Fixture iMessage body",
	}
}

func imessageSourceID(rowID int64) string {
	return "imsg-guid-" + leftPadInt(rowID, 4)
}

func imessageSourceIDs(messages []imessageCommunication) []string {
	ids := make([]string, 0, len(messages))
	for _, msg := range messages {
		ids = append(ids, msg.SourceMessageID)
	}
	sort.Strings(ids)
	return ids
}

func boolPtr(value bool) *bool {
	return &value
}

func sortedStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func isRecoverableIMessagePermissionFailure(err error, report imessageCompatibilityReport) bool {
	return err != nil && (report.Status == "permission_denied" || strings.Contains(err.Error(), "permission"))
}

func isRecoverableIMessageSourceFailure(err error, result imessageScanResult) bool {
	return err != nil && (result.Recoverable || result.ErrorKind == "unsupported_schema" || result.ErrorKind == "permission_denied")
}

func assertNoIMessageForbiddenDiagnostics(t *testing.T, surface string) {
	t.Helper()
	for _, forbidden := range []string{
		"Customer iMessage secret",
		"empty row secret body",
		"/Users/person/Library/Messages/Attachments",
		"raw attachment bytes",
		"Bearer ",
		"PAIR-",
		"unrelated chat.db content",
	} {
		if strings.Contains(surface, forbidden) {
			t.Fatalf("diagnostic leaked forbidden content %q in %q", forbidden, surface)
		}
	}
}
