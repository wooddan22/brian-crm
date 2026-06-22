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

// SourceAdapter is a scaffold adapter slot for production source implementations.
type SourceAdapter struct {
	Source SourceName
}

// Name returns the source name represented by this adapter.
func (a SourceAdapter) Name() SourceName {
	return a.Source
}

// RunSource executes one source. Scaffold behavior fails loudly until the
// corresponding implementation phase wires Apple Mail or iMessage sync.
func (a SourceAdapter) RunSource(context.Context, SourceRunRequest) (SourceRunResult, error) {
	return SourceRunResult{}, ErrNotImplemented
}
