package applemail

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"salesdeal/client/internal/localmail"
)

func TestExtractorOrdersRecordsDeterministicallyForChunkIterator(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{
			{ID: "inbox", Role: "inbox"},
			{ID: "archive", Role: "archive"},
		},
		Messages: []extractionMessage{
			phase4ExtractionMessage(30, "inbox", "msg-030", time.Date(2026, 6, 20, 12, 3, 0, 0, time.UTC)),
			phase4ExtractionMessage(10, "inbox", "msg-010", time.Date(2026, 6, 20, 12, 1, 0, 0, time.UTC)),
			phase4ExtractionMessage(20, "archive", "msg-020", time.Date(2026, 6, 20, 12, 2, 0, 0, time.UTC)),
		},
	})

	store, err := SequoiaExtractor{}.ExtractStore(context.Background(), ExtractRequest{Root: MailRoot{Path: root}, SchemaName: "macos15-sequoia"})
	if err != nil {
		t.Fatalf("ExtractStore() error = %v", err)
	}
	got := recordOrderKeys(store.Messages)
	want := []string{"archive/20/msg-020", "inbox/10/msg-010", "inbox/30/msg-030"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("record order = %#v, want deterministic mailbox/row/timestamp/source-id order %#v", got, want)
	}
}

func TestRecordChunkPlannerChunks205RecordsAndProposesPerChunkCursors(t *testing.T) {
	records := phase4Records(205)

	result, err := RecordChunkPlanner{}.PlanChunks(context.Background(), ChunkPlanRequest{Records: records, BatchSize: 500})
	if err != nil {
		t.Fatalf("PlanChunks() error = %v", err)
	}
	if got, want := chunkSizes(result.Chunks), []int{100, 100, 5}; !reflect.DeepEqual(got, want) {
		t.Fatalf("chunk sizes = %#v, want %#v", got, want)
	}
	if len(result.ChunkCursorProposals) != len(result.Chunks) {
		t.Fatalf("proposals = %d chunks = %d, want one proposal per chunk", len(result.ChunkCursorProposals), len(result.Chunks))
	}
	for idx, chunk := range result.Chunks {
		last := chunk.Records[len(chunk.Records)-1]
		proposal := result.ChunkCursorProposals[idx]
		if proposal.MailboxID != last.SourceMailbox || proposal.HighestRowID != last.RowID || proposal.TieBreakerMessageID != last.SourceMessageID {
			t.Fatalf("proposal[%d] = %#v, want cursor for last record %#v", idx, proposal, last)
		}
	}
}

func TestRecordChunkPlannerBounds1000RecordPeakBuffer(t *testing.T) {
	result, err := RecordChunkPlanner{}.PlanChunks(context.Background(), ChunkPlanRequest{Records: phase4Records(1000), BatchSize: 100})
	if err != nil {
		t.Fatalf("PlanChunks() error = %v", err)
	}
	if len(result.Chunks) != 10 {
		t.Fatalf("chunks = %d, want 10", len(result.Chunks))
	}
	if result.PeakBufferedMessages != 100 {
		t.Fatalf("PeakBufferedMessages = %d, want 100", result.PeakBufferedMessages)
	}
	for idx, chunk := range result.Chunks {
		if len(chunk.Records) > 100 {
			t.Fatalf("chunk %d size = %d, want <= 100", idx, len(chunk.Records))
		}
	}
}

func TestRecordChunkPlannerNormalizesBatchSizeAndPreservesIteratorOrder(t *testing.T) {
	records := []localmail.AppleMailRecord{
		phase4Record(3, "inbox", "msg-3"),
		phase4Record(2, "inbox", "msg-2"),
		phase4Record(1, "inbox", "msg-1"),
	}

	result, err := RecordChunkPlanner{}.PlanChunks(context.Background(), ChunkPlanRequest{Records: records, BatchSize: 0})
	if err != nil {
		t.Fatalf("PlanChunks() error = %v", err)
	}
	if got := recordOrderKeys(result.Chunks[0].Records); !reflect.DeepEqual(got, []string{"inbox/3/msg-3", "inbox/2/msg-2", "inbox/1/msg-1"}) {
		t.Fatalf("chunk order = %#v, want planner to preserve already-ordered iterator stream", got)
	}
	if result.PeakBufferedMessages != 3 {
		t.Fatalf("PeakBufferedMessages = %d, want 3", result.PeakBufferedMessages)
	}
}

func TestScanChunkPlanningAdvancesCursorPastDeterministicItemFailures(t *testing.T) {
	root := newExtractionSQLiteRoot(t, "macos15-sequoia", extractionFixture{
		Mailboxes: []localmail.AppleMailMailbox{{ID: "inbox", Role: "inbox"}},
		Messages: []extractionMessage{
			phase4ExtractionMessage(1, "inbox", "good-1", time.Date(2026, 6, 20, 12, 0, 1, 0, time.UTC)),
			phase4ExtractionMessage(2, "inbox", "missing-2", time.Date(2026, 6, 20, 12, 0, 2, 0, time.UTC)),
			phase4ExtractionMessage(3, "inbox", "good-3", time.Date(2026, 6, 20, 12, 0, 3, 0, time.UTC)),
		},
	})
	if err := os.Remove(filepath.Join(root, "Messages", "inbox", "missing-2.emlx")); err != nil {
		t.Fatalf("Remove missing fixture message error = %v", err)
	}

	result, err := NewAdapter(nil).Scan(context.Background(), ScanRequest{Root: root, BatchSize: 2})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}
	if result.Metadata.Skipped != 1 || result.CursorProposal.HighestRowID != 3 {
		t.Fatalf("metadata=%#v cursor=%#v, want one deterministic skip and cursor past scanned items", result.Metadata, result.CursorProposal)
	}
	if got, want := chunkSizes(result.Chunks), []int{2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("chunk sizes = %#v, want %#v", got, want)
	}
	if result.ChunkCursorProposals[0].HighestRowID != 3 {
		t.Fatalf("chunk cursor = %#v, want last emitted record cursor", result.ChunkCursorProposals[0])
	}
}

func phase4Records(count int) []localmail.AppleMailRecord {
	records := make([]localmail.AppleMailRecord, 0, count)
	for rowID := 1; rowID <= count; rowID++ {
		records = append(records, phase4Record(int64(rowID), "inbox", "msg-"+strconv.Itoa(rowID)))
	}
	return records
}

func phase4Record(rowID int64, mailbox, sourceID string) localmail.AppleMailRecord {
	return localmail.AppleMailRecord{
		RowID:           rowID,
		SourceMailbox:   mailbox,
		SourceMessageID: sourceID,
		OccurredAt:      time.Date(2026, 6, 20, 12, 0, int(rowID), 0, time.UTC),
	}
}

func phase4ExtractionMessage(rowID int64, mailbox, sourceID string, occurredAt time.Time) extractionMessage {
	return extractionMessage{
		RowID:           rowID,
		SourceAccount:   "work@example.test",
		SourceMailbox:   mailbox,
		SourceMessageID: sourceID,
		OccurredAt:      occurredAt,
		Subject:         "Phase 4 " + sourceID,
	}
}

func chunkSizes(chunks []RecordChunk) []int {
	out := make([]int, 0, len(chunks))
	for _, chunk := range chunks {
		out = append(out, len(chunk.Records))
	}
	return out
}

func recordOrderKeys(records []localmail.AppleMailRecord) []string {
	out := make([]string, 0, len(records))
	for _, record := range records {
		out = append(out, record.SourceMailbox+"/"+strconv.FormatInt(record.RowID, 10)+"/"+record.SourceMessageID)
	}
	return out
}
