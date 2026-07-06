package applemail

import (
	"context"

	"salesdeal/client/internal/localmail"
)

const maxRecordChunkSize = 100

// ChunkPlanner creates bounded Apple Mail record chunks and one cursor proposal
// per chunk.
type ChunkPlanner interface {
	PlanChunks(context.Context, ChunkPlanRequest) (ChunkPlanResult, error)
}

// RecordChunkPlanner is the scaffold slot for adapter-side record pagination.
type RecordChunkPlanner struct{}

// PlanChunks returns bounded chunks and cursor proposals based on the ordered
// Apple Mail records supplied by the scan adapter.
func (RecordChunkPlanner) PlanChunks(ctx context.Context, request ChunkPlanRequest) (ChunkPlanResult, error) {
	if err := ctx.Err(); err != nil {
		return ChunkPlanResult{}, err
	}
	batchSize := normalizeRecordChunkBatchSize(request.BatchSize)
	result := ChunkPlanResult{}
	buffer := make([]localmail.AppleMailRecord, 0, batchSize)
	flush := func() {
		if len(buffer) == 0 {
			return
		}
		records := make([]localmail.AppleMailRecord, len(buffer))
		copy(records, buffer)
		result.Chunks = append(result.Chunks, RecordChunk{Records: records})
		result.ChunkCursorProposals = append(result.ChunkCursorProposals, adapterCursorForRecord(records[len(records)-1]))
		buffer = buffer[:0]
	}

	for _, record := range request.Records {
		if err := ctx.Err(); err != nil {
			return ChunkPlanResult{}, err
		}
		buffer = append(buffer, record)
		if len(buffer) > result.PeakBufferedMessages {
			result.PeakBufferedMessages = len(buffer)
		}
		if len(buffer) == batchSize {
			flush()
		}
	}
	flush()
	return result, nil
}

func normalizeRecordChunkBatchSize(batchSize int) int {
	if batchSize <= 0 || batchSize > maxRecordChunkSize {
		return maxRecordChunkSize
	}
	return batchSize
}
