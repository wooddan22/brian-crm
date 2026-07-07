package manualsync

import (
	"context"
	"errors"

	"salesdeal/client/internal/applemail"
	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

// ProductionAppleMailSourceDependencies are the production seams required to
// build the Manual Sync Apple Mail source runner.
type ProductionAppleMailSourceDependencies struct {
	APIURLProvider   APIURLProvider
	TokenProvider    cloudsync.TokenProvider
	WatermarkStore   watermark.Store
	AppleMailAdapter AppleMailAdapter
	CloudSync        CloudSyncRunner
}

// ProductionAppleMailSourceRunner is the production source runner plus
// non-secret evidence that tests and acceptance harnesses can inspect.
type ProductionAppleMailSourceRunner struct {
	Runner   syncengine.SourceRunner
	Wiring   Wiring
	Evidence ProductionWiringEvidence
}

// ProductionWiringEvidence reports production Manual Sync wiring without
// exposing private helper functions or sensitive configuration values.
type ProductionWiringEvidence struct {
	Wiring                              Wiring
	SourceRunnerCount                   int
	SourceNames                         []syncengine.SourceName
	BuiltWithAPIURLConfig               bool
	BuiltWithTokenProvider              bool
	BuiltWithCloudSyncClient            bool
	BuiltWithDurableWatermarkStore      bool
	BuiltWithProductionAppleMailAdapter bool
}

// NewProductionAppleMailSourceRunner constructs the production Apple Mail
// source runner through the syncengine source-adapter slot.
func NewProductionAppleMailSourceRunner(deps ProductionAppleMailSourceDependencies) (ProductionAppleMailSourceRunner, error) {
	if deps.APIURLProvider == nil {
		return ProductionAppleMailSourceRunner{}, errors.New("manual sync api url provider is required")
	}
	if deps.TokenProvider == nil {
		return ProductionAppleMailSourceRunner{}, errors.New("manual sync token provider is required")
	}
	if deps.WatermarkStore == nil {
		return ProductionAppleMailSourceRunner{}, errors.New("manual sync watermark store is required")
	}

	adapter := deps.AppleMailAdapter
	if adapter == nil {
		adapter = ProductionAppleMailAdapter{Adapter: applemail.NewAdapter(deps.WatermarkStore)}
	}
	cloudRunner := deps.CloudSync
	if cloudRunner == nil {
		cloudRunner = cloudsync.NewClient(cloudsync.Config{
			BatchSize:      cloudsync.DefaultBatchSize,
			MaxAttempts:    cloudsync.DefaultAttempts,
			TokenProvider:  deps.TokenProvider,
			WatermarkStore: deps.WatermarkStore,
			Transport: cloudsync.HTTPTransport{
				TokenProvider: deps.TokenProvider,
			},
			RetryPolicy: cloudsync.StandardRetryPolicy{MaxAttempts: cloudsync.DefaultAttempts},
		})
	}

	sourceRunner := NewAppleMailSourceRunner(AppleMailSourceDependencies{
		Adapter:        adapter,
		CloudSync:      cloudRunner,
		APIURLProvider: deps.APIURLProvider,
		TokenProvider:  deps.TokenProvider,
		WatermarkStore: deps.WatermarkStore,
	})
	runner := syncengine.NewAppleMailSourceAdapter(sourceRunner.RunSource)
	wiring := productionAppleMailWiring(deps)
	evidence := ProductionWiringEvidence{
		Wiring:                              wiring,
		SourceRunnerCount:                   1,
		SourceNames:                         []syncengine.SourceName{runner.Name()},
		BuiltWithAPIURLConfig:               deps.APIURLProvider != nil,
		BuiltWithTokenProvider:              deps.TokenProvider != nil,
		BuiltWithCloudSyncClient:            cloudRunner != nil,
		BuiltWithDurableWatermarkStore:      isDurableWatermarkStore(deps.WatermarkStore),
		BuiltWithProductionAppleMailAdapter: adapter != nil,
	}
	return ProductionAppleMailSourceRunner{
		Runner:   runner,
		Wiring:   wiring,
		Evidence: evidence,
	}, nil
}

// ProductionAppleMailAdapter adapts the existing applemail.Adapter to the
// Manual Sync source-runner boundary.
type ProductionAppleMailAdapter struct {
	Adapter applemail.Adapter
}

func (a ProductionAppleMailAdapter) DiscoverAndScan(ctx context.Context, request AppleMailDiscoverRequest) (AppleMailScanResult, error) {
	result, err := a.Adapter.DiscoverAndScan(ctx, applemail.DiscoverRequest{
		DefaultRoot:  request.DefaultRoot,
		OverrideRoot: request.OverrideRoot,
		BatchSize:    request.BatchSize,
	})
	streams := make([]Stream, 0, len(result.ScannedMailboxIDs))
	for _, id := range result.ScannedMailboxIDs {
		streams = append(streams, Stream{ID: id, Eligible: true})
	}
	return AppleMailScanResult{
		Streams:                     streams,
		Diagnostics:                 append([]string(nil), result.Diagnostics...),
		PeakBufferedMessages:        result.PeakBufferedMessages,
		LoadedFullMailboxBeforeEmit: result.LoadedFullMailboxBeforeEmit,
	}, err
}

func productionAppleMailWiring(deps ProductionAppleMailSourceDependencies) Wiring {
	return Wiring{
		SourceRunnerFactory: "syncengine.NewAppleMailSourceAdapter",
		AppleMailAdapter:    "production",
		CloudSyncClient:     "production",
		APIURLConfig:        "production",
		TokenStore:          "production",
		WatermarkStore:      watermarkStoreWiring(deps.WatermarkStore),
	}
}

func watermarkStoreWiring(store watermark.Store) string {
	if isDurableWatermarkStore(store) {
		return "durable"
	}
	return "production"
}

func isDurableWatermarkStore(store watermark.Store) bool {
	_, ok := store.(*watermark.SQLiteStore)
	return ok
}
