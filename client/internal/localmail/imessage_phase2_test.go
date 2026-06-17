package localmail

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIMessageCursorComparatorUsesRowIDTimestampAndTieBreaker(t *testing.T) {
	baseTime := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		left  IMessageCursor
		right IMessageCursor
		want  int
	}{
		{
			name:  "row id sorts first",
			left:  IMessageCursor{HighestRowID: 11, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-b"},
			right: IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime.Add(-time.Hour), TieBreakerIdentity: "guid-a"},
			want:  -1,
		},
		{
			name:  "timestamp breaks row id ties",
			left:  IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime.Add(time.Minute), TieBreakerIdentity: "guid-a"},
			right: IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-z"},
			want:  1,
		},
		{
			name:  "guid identity breaks timestamp ties",
			left:  IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-a"},
			right: IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-b"},
			want:  -1,
		},
		{
			name:  "revision identity participates in tie breaker",
			left:  IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-a#edit:2"},
			right: IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-a#edit:3"},
			want:  -1,
		},
		{
			name:  "equal cursor positions",
			left:  IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-a"},
			right: IMessageCursor{HighestRowID: 12, LastSourceTimestamp: baseTime, TieBreakerIdentity: "guid-a"},
			want:  0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compareIMessageCursors(tt.left, tt.right)
			if sign(got) != tt.want {
				t.Fatalf("compareIMessageCursors(%#v, %#v) = %d, want sign %d", tt.left, tt.right, got, tt.want)
			}
			reversed := compareIMessageCursors(tt.right, tt.left)
			if sign(reversed) != -tt.want {
				t.Fatalf("reverse compare = %d, want sign %d", reversed, -tt.want)
			}
		})
	}
}

func TestIMessageScanFirstRunLookbackBoundaryAndLimit(t *testing.T) {
	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	reader := IMessageReader{}
	result, err := reader.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{
			Layout: "macos15-sequoia-messages",
			Now:    now,
			Records: []IMessageRecord{
				imessagePhase2Record(1, "outside", now.AddDate(0, 0, -31)),
				imessagePhase2Record(2, "inside", now.AddDate(0, 0, -30).Add(time.Second)),
				imessagePhase2Record(3, "boundary", now.AddDate(0, 0, -30)),
			},
		},
		InitialLookbackDays: 30,
		BatchSize:           100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if !result.InitializedFromBoundary.Equal(now.AddDate(0, 0, -30)) {
		t.Fatalf("InitializedFromBoundary = %v, want %v", result.InitializedFromBoundary, now.AddDate(0, 0, -30))
	}
	if got := strings.Join(phase2SourceIDs(result.Communications), ","); got != "inside,boundary" {
		t.Fatalf("emitted IDs = %q, want inside,boundary", got)
	}

	rejected, err := reader.Scan(context.Background(), IMessageScanRequest{
		Store:               IMessageStore{Layout: "macos15-sequoia-messages", Now: now},
		InitialLookbackDays: 31,
	})
	if !errors.Is(err, ErrIMessageLookbackTooLarge) {
		t.Fatalf("Scan() error = %v, want ErrIMessageLookbackTooLarge", err)
	}
	if rejected.WatermarkAdvanced {
		t.Fatalf("WatermarkAdvanced = true, want false for rejected lookback")
	}
}

func TestIMessageScanUsesCompoundCursorFilter(t *testing.T) {
	cursorTime := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	cursor := IMessageCursor{
		HighestRowID:        200,
		LastSourceTimestamp: cursorTime,
		TieBreakerIdentity:  "guid-200-b",
	}
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store: IMessageStore{Layout: "macos15-sequoia-messages", Records: []IMessageRecord{
			imessagePhase2Record(199, "guid-199", cursorTime.Add(-time.Minute)),
			imessagePhase2Record(200, "guid-200-a", cursorTime),
			imessagePhase2Record(200, "guid-200-c", cursorTime),
			imessagePhase2Record(201, "guid-201", cursorTime.Add(time.Minute)),
		}},
		Cursor:    &cursor,
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if got := strings.Join(phase2SourceIDs(result.Communications), ","); got != "guid-200-c,guid-201" {
		t.Fatalf("emitted IDs = %q, want guid-200-c,guid-201", got)
	}
	if result.CursorProposal.HighestRowID != 201 || result.CursorProposal.TieBreakerIdentity != "guid-201" {
		t.Fatalf("CursorProposal = %#v, want last emitted row", result.CursorProposal)
	}
}

func TestIMessageScanDeterministicChunksCappedAtOneHundred(t *testing.T) {
	records := make([]IMessageRecord, 0, 205)
	for rowID := int64(205); rowID >= 1; rowID-- {
		records = append(records, imessagePhase2Record(rowID, "guid-"+leftPadTestInt(rowID), time.Date(2026, 6, 15, 10, int(rowID%60), 0, 0, time.UTC)))
	}
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:     IMessageStore{Layout: "macos14-sonoma-messages", Records: records},
		BatchSize: 100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if len(result.Chunks) != 3 {
		t.Fatalf("chunk count = %d, want 3", len(result.Chunks))
	}
	var flattened []string
	for idx, chunk := range result.Chunks {
		if len(chunk) > 100 {
			t.Fatalf("chunk %d length = %d, want <= 100", idx, len(chunk))
		}
		flattened = append(flattened, phase2SourceIDs(chunk)...)
	}
	if len(flattened) != 205 {
		t.Fatalf("flattened count = %d, want 205", len(flattened))
	}
	if flattened[0] != "guid-0001" || flattened[204] != "guid-0205" {
		t.Fatalf("flattened boundary IDs = %q/%q, want guid-0001/guid-0205", flattened[0], flattened[204])
	}
}

func TestIMessageScanReportsBoundedBufferingAndAvoidsFullHistoryScan(t *testing.T) {
	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)
	records := make([]IMessageRecord, 0, 250)
	for rowID := int64(1); rowID <= 250; rowID++ {
		occurredAt := now.AddDate(0, 0, -60)
		if rowID > 230 {
			occurredAt = now.Add(-time.Duration(rowID) * time.Minute)
		}
		records = append(records, imessagePhase2Record(rowID, fmt.Sprintf("guid-%03d", rowID), occurredAt))
	}
	result, err := IMessageReader{}.Scan(context.Background(), IMessageScanRequest{
		Store:               IMessageStore{Layout: "macos15-sequoia-messages", Now: now, Records: records},
		InitialLookbackDays: 7,
		BatchSize:           100,
	})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.Metadata.Scanned != 20 {
		t.Fatalf("Scanned = %d, want only 20 records inside lookback window", result.Metadata.Scanned)
	}
	if result.PeakBufferedMessages > 100 {
		t.Fatalf("PeakBufferedMessages = %d, want <= 100", result.PeakBufferedMessages)
	}
	if result.LoadedFullDatabaseBeforeEmit {
		t.Fatalf("LoadedFullDatabaseBeforeEmit = true, want false")
	}
}

func imessagePhase2Record(rowID int64, guid string, occurredAt time.Time) IMessageRecord {
	return IMessageRecord{
		RowID:              rowID,
		GUID:               guid,
		OccurredAt:         occurredAt,
		IsFromMe:           boolTestPtr(false),
		ChatID:             "chat-direct",
		ParticipantHandles: []string{"+15551230000"},
		SourceAccount:      "user@icloud.example",
		BodyText:           "Fixture iMessage body",
	}
}

func phase2SourceIDs(messages []IMessageCommunication) []string {
	ids := make([]string, 0, len(messages))
	for _, msg := range messages {
		ids = append(ids, msg.SourceMessageID)
	}
	return ids
}

func boolTestPtr(value bool) *bool {
	return &value
}

func leftPadTestInt(value int64) string {
	return strings.Repeat("0", 4-len(strconv.FormatInt(value, 10))) + strconv.FormatInt(value, 10)
}

func sign(value int) int {
	switch {
	case value < 0:
		return -1
	case value > 0:
		return 1
	default:
		return 0
	}
}
