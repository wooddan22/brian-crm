package syncengine

import "context"

// SourceRunner executes one local source within an admitted global run.
// Implementations must respect context cancellation and return sanitized errors.
type SourceRunner interface {
	Name() SourceName
	RunSource(context.Context, SourceRunRequest) (SourceRunResult, error)
}

// SourceRunRequest contains the source-local facts supplied by the coordinator.
type SourceRunRequest struct {
	Trigger Trigger
}

// SourceRunResult is the source-local observable result consumed by the coordinator.
type SourceRunResult struct {
	Summary            SourceSummary
	Attempted          int
	Created            int
	Duplicate          int
	Invalid            int
	Quarantined        int
	Errors             int
	SharedBlocker      SharedBlocker
	RequiresUserAction bool
	DurableWatermark   string
	RetryEligibleWork  []string
}

// SourceRunFunc is the injectable production slot used by source adapters.
type SourceRunFunc func(context.Context, SourceRunRequest) (SourceRunResult, error)

// SourceAdapter is a scaffold adapter slot for production source implementations.
type SourceAdapter struct {
	Source SourceName
	Run    SourceRunFunc
}

// NewAppleMailSourceAdapter creates the orchestrator-facing Apple Mail adapter
// around an injected source runner.
func NewAppleMailSourceAdapter(run SourceRunFunc) SourceAdapter {
	return SourceAdapter{Source: SourceAppleMail, Run: run}
}

// NewIMessageSourceAdapter creates the orchestrator-facing iMessage adapter
// around an injected source runner.
func NewIMessageSourceAdapter(run SourceRunFunc) SourceAdapter {
	return SourceAdapter{Source: SourceIMessage, Run: run}
}

// Name returns the source name represented by this adapter.
func (a SourceAdapter) Name() SourceName {
	return a.Source
}

// RunSource executes one source through its injected production slot. A missing
// runner fails before any local database or cloud side effects can occur.
func (a SourceAdapter) RunSource(ctx context.Context, req SourceRunRequest) (SourceRunResult, error) {
	if a.Run == nil {
		return SourceRunResult{}, ErrNotImplemented
	}
	return a.Run(ctx, req)
}
