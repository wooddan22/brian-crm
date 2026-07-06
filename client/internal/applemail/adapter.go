package applemail

import (
	"context"

	"salesdeal/client/internal/watermark"
)

// Adapter is the production entrypoint for discovering, probing, scanning, and
// syncing local Apple Mail data. It must read local source files only through
// read-only access paths.
type Adapter struct {
	WatermarkStore watermark.Store
}

// NewAdapter returns an Apple Mail adapter with the supplied durable watermark
// store used by sync-chunk operations.
func NewAdapter(store watermark.Store) Adapter {
	return Adapter{WatermarkStore: store}
}

// Probe reports whether the requested Mail root has a supported schema and is
// eligible for scan. It must not emit messages or advance durable progress.
func (a Adapter) Probe(ctx context.Context, request ProbeRequest) (ProbeReport, error) {
	if err := ctx.Err(); err != nil {
		return ProbeReport{}, err
	}
	return ProbeReport{}, ErrNotImplemented
}

// Scan reads a supported Mail root into the existing localmail Apple Mail store
// boundary, returning recoverable source failures for unsupported, permission,
// or locked/busy stores without advancing durable progress.
func (a Adapter) Scan(ctx context.Context, request ScanRequest) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	return ScanResult{}, ErrNotImplemented
}

// DiscoverAndScan resolves the effective Mail root and then performs a scan
// against only that root.
func (a Adapter) DiscoverAndScan(ctx context.Context, request DiscoverRequest) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	return ScanResult{}, ErrNotImplemented
}

// RunSyncChunk applies one cloud outcome to the proposed Apple Mail cursor.
// Implementations must advance durable progress only for safe item outcomes.
func (a Adapter) RunSyncChunk(ctx context.Context, request SyncChunkRequest) (SyncChunkResult, error) {
	if err := ctx.Err(); err != nil {
		return SyncChunkResult{}, err
	}
	return SyncChunkResult{}, ErrNotImplemented
}
