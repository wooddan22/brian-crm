package manualsync

import (
	"context"
	"errors"
	"strconv"
	"time"

	"salesdeal/client/internal/applemail"
	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/localmail"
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
	ProgressReporter StatusRecorder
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
		Adapter:          adapter,
		CloudSync:        cloudRunner,
		APIURLProvider:   deps.APIURLProvider,
		TokenProvider:    deps.TokenProvider,
		WatermarkStore:   deps.WatermarkStore,
		ProgressReporter: deps.ProgressReporter,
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
	chunks := appleMailChunksForManualSync(result)
	return AppleMailScanResult{
		Streams:                     streams,
		Chunks:                      chunks,
		Diagnostics:                 append([]string(nil), result.Diagnostics...),
		PeakBufferedMessages:        result.PeakBufferedMessages,
		LoadedFullMailboxBeforeEmit: result.LoadedFullMailboxBeforeEmit,
	}, err
}

func appleMailChunksForManualSync(result applemail.ScanResult) []AppleMailMessageChunk {
	if len(result.Messages) == 0 {
		return nil
	}
	chunks := make([]AppleMailMessageChunk, 0, len(result.Chunks))
	offset := 0
	for i, recordChunk := range result.Chunks {
		if offset >= len(result.Messages) {
			break
		}
		size := len(recordChunk.Records)
		if size <= 0 {
			continue
		}
		end := offset + size
		if end > len(result.Messages) {
			end = len(result.Messages)
		}
		proposed := watermark.CursorEnvelope{}
		if i < len(result.ChunkCursorProposals) {
			proposed = appleMailCursorEnvelopeForManualSync(result.ChunkCursorProposals[i])
		}
		messages := cloudMessagesForManualSync(result.Messages[offset:end], proposed)
		chunks = append(chunks, AppleMailMessageChunk{
			StreamID:       streamIDForManualSyncChunk(messages, proposed),
			Messages:       messages,
			ProposedCursor: proposed,
		})
		offset = end
	}
	if len(chunks) == 0 && len(result.Messages) > 0 {
		proposed := appleMailCursorEnvelopeForManualSync(result.CursorProposal)
		messages := cloudMessagesForManualSync(result.Messages, proposed)
		chunks = append(chunks, AppleMailMessageChunk{
			StreamID:       streamIDForManualSyncChunk(messages, proposed),
			Messages:       messages,
			ProposedCursor: proposed,
		})
	}
	return chunks
}

func cloudMessagesForManualSync(messages []localmail.Message, proposed watermark.CursorEnvelope) []cloudsync.Message {
	out := make([]cloudsync.Message, 0, len(messages))
	for _, message := range messages {
		out = append(out, cloudsync.Message{
			LocalMessage:    message,
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
			ProposedCursor:  proposed,
		})
	}
	return out
}

func streamIDForManualSyncChunk(messages []cloudsync.Message, proposed watermark.CursorEnvelope) string {
	if len(messages) > 0 && messages[0].LocalMessage.SourceMailbox != "" {
		return messages[0].LocalMessage.SourceMailbox
	}
	if proposed.Values != nil {
		return proposed.Values["mailbox_id"]
	}
	return ""
}

func appleMailCursorEnvelopeForManualSync(cursor localmail.AppleMailCursor) watermark.CursorEnvelope {
	timestamp := cursor.LastSourceTimestamp
	if timestamp.IsZero() {
		timestamp = time.Unix(0, 0).UTC()
	}
	mailboxID := cursor.MailboxID
	if mailboxID == "" {
		mailboxID = "default"
	}
	tieBreaker := cursor.TieBreakerMessageID
	if tieBreaker == "" {
		tieBreaker = "initial"
	}
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: string(syncengine.SourceAppleMail),
		Values: map[string]string{
			"mailbox_id":             mailboxID,
			"highest_rowid":          strconv.FormatInt(cursor.HighestRowID, 10),
			"last_source_timestamp":  timestamp.UTC().Format(time.RFC3339Nano),
			"tie_breaker_message_id": tieBreaker,
		},
	}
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
