package localmail

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestIMessageNormalizeUsesGUIDIdentityAndSkipsMissingGUID(t *testing.T) {
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{
			imessagePhase3Record(10, " guid-10 "),
			imessagePhase3Record(11, " "),
		}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Communications) != 1 {
		t.Fatalf("communication count = %d, want 1", len(result.Communications))
	}
	comm := result.Communications[0]
	if comm.SourceMessageID != "guid-10" || comm.ClientMessageID != "guid-10" {
		t.Fatalf("identity = %q/%q, want GUID only", comm.SourceMessageID, comm.ClientMessageID)
	}
	if result.Metadata.MissingGUID != 1 || strings.Contains(strings.Join(result.Diagnostics, "\n"), "11") {
		t.Fatalf("metadata/diagnostics = %#v/%#v, want missing GUID counted without ROWID", result.Metadata, result.Diagnostics)
	}
}

func TestIMessageNormalizeTimestampValidAndInvalidVariants(t *testing.T) {
	occurredAt := time.Date(2026, 6, 15, 17, 30, 0, 0, time.FixedZone("MDT", -6*60*60))
	validRaw := imessagePhase3Record(20, "valid-raw")
	validRaw.OccurredAt = time.Time{}
	validRaw.RawDate = "2026-06-15T17:30:00-06:00"

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{
			func() IMessageRecord {
				record := imessagePhase3Record(21, "valid-occurred-at")
				record.OccurredAt = occurredAt
				return record
			}(),
			validRaw,
			func() IMessageRecord {
				record := imessagePhase3Record(22, "missing-time")
				record.OccurredAt = time.Time{}
				return record
			}(),
			func() IMessageRecord {
				record := imessagePhase3Record(23, "zero-raw")
				record.RawDate = "0"
				return record
			}(),
			func() IMessageRecord {
				record := imessagePhase3Record(24, "bad-raw")
				record.RawDate = "not-a-messages-date"
				return record
			}(),
		}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Communications) != 2 {
		t.Fatalf("communication count = %d, want 2", len(result.Communications))
	}
	gotTimes := map[string]string{}
	for _, comm := range result.Communications {
		gotTimes[comm.SourceMessageID] = comm.SourceOccurredAt
	}
	if gotTimes["valid-occurred-at"] != occurredAt.UTC().Format(time.RFC3339) {
		t.Fatalf("valid occurred-at timestamp = %q, want %q", gotTimes["valid-occurred-at"], occurredAt.UTC().Format(time.RFC3339))
	}
	if gotTimes["valid-raw"] != "2026-06-15T23:30:00Z" {
		t.Fatalf("valid raw timestamp = %q, want UTC RFC3339", gotTimes["valid-raw"])
	}
	if result.Metadata.InvalidTimestamp != 3 {
		t.Fatalf("InvalidTimestamp = %d, want 3", result.Metadata.InvalidTimestamp)
	}
}

func TestIMessageNormalizeDirectionMappingAndMissingDirectionSkip(t *testing.T) {
	outbound := imessagePhase3Record(30, "outbound")
	outbound.IsFromMe = boolTestPtr(true)
	inbound := imessagePhase3Record(31, "inbound")
	inbound.IsFromMe = boolTestPtr(false)
	missing := imessagePhase3Record(32, "missing-direction")
	missing.IsFromMe = nil

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:     IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{outbound, inbound, missing}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	got := map[string]string{}
	for _, comm := range result.Communications {
		got[comm.SourceMessageID] = comm.Direction
	}
	if got["outbound"] != "outbound" || got["inbound"] != "inbound" {
		t.Fatalf("directions = %#v, want outbound/inbound mapping", got)
	}
	if result.Metadata.InvalidDirection != 1 {
		t.Fatalf("InvalidDirection = %d, want 1", result.Metadata.InvalidDirection)
	}
}

func TestIMessageNormalizeStableSourceAccountSelection(t *testing.T) {
	withRecordAccount := imessagePhase3Record(40, "record-account")
	withRecordAccount.SourceAccount = " User@ICloud.Example "
	withRequestAccount := imessagePhase3Record(41, "request-account")
	withRequestAccount.SourceAccount = ""
	withFallback := imessagePhase3Record(42, "fallback-account")
	withFallback.SourceAccount = ""

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:         IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{withRecordAccount, withRequestAccount}},
		SourceAccount: " request@icloud.example ",
		BatchSize:     100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	got := map[string]string{}
	for _, comm := range result.Communications {
		got[comm.SourceMessageID] = comm.SourceAccount
	}
	if got["record-account"] != "user@icloud.example" || got["request-account"] != "request@icloud.example" {
		t.Fatalf("accounts = %#v, want record account preferred then request fallback", got)
	}

	fallbackResult, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:     IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{withFallback}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("fallback Scan() error = %v", err)
	}
	if fallbackResult.Communications[0].SourceAccount != "local-device:imessage" {
		t.Fatalf("fallback SourceAccount = %q, want deterministic local fallback", fallbackResult.Communications[0].SourceAccount)
	}
}

func TestIMessageNormalizeTextFieldsAndParticipants(t *testing.T) {
	group := imessagePhase3Record(50, "group")
	group.ChatID = " chat-group "
	group.ChatKind = "group"
	group.SourceAccount = "USER@ICLOUD.EXAMPLE"
	group.ParticipantHandles = []string{" +15550000002 ", "User@ICloud.Example", "+15550000001", "+15550000002", ""}
	group.BodyText = "hello group"

	direct := imessagePhase3Record(51, "direct")
	direct.ChatID = "chat-direct"
	direct.ChatKind = "direct"
	direct.ParticipantHandles = []string{"Friend@Example.COM", "+15550000003"}

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:     IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{group, direct}},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	got := map[string]IMessageCommunication{}
	for _, comm := range result.Communications {
		got[comm.SourceMessageID] = comm
	}
	if comm := got["group"]; comm.SourceSystem != "imessage" || comm.SourceKind != "imessage" || comm.SourceChatID != "chat-group" || comm.BodyText != "hello group" {
		t.Fatalf("group communication = %#v, want normalized text fields", comm)
	}
	if handles := strings.Join(got["group"].ParticipantHandles, ","); handles != "+15550000001,+15550000002,user@icloud.example" {
		t.Fatalf("group handles = %q, want normalized deduped set", handles)
	}
	if handles := strings.Join(got["direct"].ParticipantHandles, ","); handles != "+15550000003,friend@example.com" {
		t.Fatalf("direct handles = %q, want normalized one-on-one set", handles)
	}
}

func TestIMessageNormalizeSkipsEmptyAndDeletedRowsWithSanitizedDiagnostics(t *testing.T) {
	empty := imessagePhase3Record(60, "empty")
	empty.BodyText = " "
	deleted := imessagePhase3Record(61, "deleted")
	deleted.Deleted = true

	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout:           "macos15-sequoia-messages",
			Records:          []IMessageRecord{empty, deleted},
			DiagnosticInputs: []string{"empty row secret body", "/Users/person/Library/Messages/Attachments/private.png"},
		},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Communications) != 0 {
		t.Fatalf("communications = %#v, want empty and deleted rows skipped", result.Communications)
	}
	if result.Metadata.SkippedEmpty != 1 {
		t.Fatalf("SkippedEmpty = %d, want 1", result.Metadata.SkippedEmpty)
	}
	diagnostics := strings.Join(result.Diagnostics, "\n")
	for _, forbidden := range []string{"empty row secret body", "/Users/person/Library/Messages/Attachments", "Fixture iMessage body"} {
		if strings.Contains(diagnostics, forbidden) {
			t.Fatalf("diagnostics leaked %q in %q", forbidden, diagnostics)
		}
	}
	if !strings.Contains(diagnostics, "skipped empty imessage row") || !strings.Contains(diagnostics, "skipped deleted imessage row") {
		t.Fatalf("diagnostics = %q, want sanitized skip reasons", diagnostics)
	}
}

func imessagePhase3Record(rowID int64, guid string) IMessageRecord {
	return IMessageRecord{
		RowID:              rowID,
		GUID:               guid,
		OccurredAt:         time.Date(2026, 6, 15, 10, int(rowID%60), 0, 0, time.UTC),
		IsFromMe:           boolTestPtr(false),
		ChatID:             "chat-direct",
		ChatKind:           "direct",
		ParticipantHandles: []string{"+15551230000", "user@icloud.example"},
		SourceAccount:      "user@icloud.example",
		BodyText:           "Fixture iMessage body",
	}
}
