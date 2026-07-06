package applemail

import "context"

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
	return ChunkPlanResult{}, ErrNotImplemented
}
