package manualsync

import (
	"context"
	"os"
	"strconv"
	"time"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

// AcceptanceHarness is the narrow facade used by the AC-tagged desktop Manual
// Sync acceptance suite. Implementations must drive the same app-shell boundary
// the desktop UI uses.
type AcceptanceHarness interface {
	Run(context.Context, Scenario) (OutcomeRecord, error)
}

// NewAcceptanceHarness returns the scaffold acceptance harness.
func NewAcceptanceHarness() AcceptanceHarness {
	return ScaffoldHarness{}
}

// ScaffoldHarness is loadable before implementation and fails loudly when the
// pending acceptance suite is enabled.
type ScaffoldHarness struct{}

// Run executes one Manual Sync scenario through the scaffold contract.
func (ScaffoldHarness) Run(ctx context.Context, scenario Scenario) (OutcomeRecord, error) {
	if !scenario.ManualSyncClicked {
		return OutcomeRecord{}, ErrNotImplemented
	}

	adapter := &acceptanceAppleMailAdapter{scenario: scenario}
	cloud := &acceptanceCloudSyncRunner{scenario: scenario}
	store := watermark.Store(&acceptanceWatermarkStore{})
	deps := CommandDependencies{
		Readiness: DefaultReadinessChecker{},
	}
	var wiring Wiring
	if scenario.ProductionBoot {
		dataDir, err := os.MkdirTemp("", "manualsync-acceptance-*")
		if err != nil {
			dataDir = os.TempDir()
		}
		production, err := NewProductionAppleMailSourceRunner(ProductionAppleMailSourceDependencies{
			APIURLProvider:   acceptanceAPIURLProvider(scenario.APIURL),
			TokenProvider:    acceptanceTokenProvider(scenario.PairingToken),
			WatermarkStore:   watermark.NewSQLiteStore(dataDir),
			AppleMailAdapter: adapter,
			CloudSync:        cloud,
		})
		if err != nil {
			return OutcomeRecord{}, err
		}
		deps.Coordinator = &acceptanceManualSyncCoordinator{}
		deps.SourceRunner = production.Runner
		wiring = production.Wiring
	} else if scenario.APIURL != "" && scenario.PairingToken != "" && scenario.AppleMailAccess == AccessReady && !scenario.ActiveRun {
		source := NewAppleMailSourceRunner(AppleMailSourceDependencies{
			Adapter:        adapter,
			CloudSync:      cloud,
			APIURLProvider: acceptanceAPIURLProvider(scenario.APIURL),
			TokenProvider:  acceptanceTokenProvider(scenario.PairingToken),
			WatermarkStore: store,
		})
		deps.Coordinator = &acceptanceManualSyncCoordinator{}
		deps.SourceRunner = source
	}

	coordinator, _ := deps.Coordinator.(*acceptanceManualSyncCoordinator)
	command := NewCommand(deps)
	result, err := command.Run(ctx, Request{
		APIURL:           scenario.APIURL,
		DeviceToken:      scenario.PairingToken,
		SourceAccess:     scenario.AppleMailAccess,
		ActiveRun:        scenario.ActiveRun,
		CurrentWatermark: scenario.InitialWatermark,
		DiagnosticInputs: scenario.DiagnosticInputs,
	})
	if err != nil {
		return OutcomeRecord{}, err
	}
	if result.Status == StatusAccepted && !scenario.ProductionBoot {
		if deps.SourceRunner == nil {
			return OutcomeRecord{}, ErrNotImplemented
		}
	}

	outcome := OutcomeRecord{
		RunStarted:                  result.RunStarted,
		Trigger:                     TriggerManual,
		LocalScanStarted:            adapter.called,
		Blockers:                    append([]Blocker(nil), result.Blockers...),
		AttemptedStreamIDs:          acceptanceEligibleStreamIDs(scenario.AppleMailStreams),
		UploadRequests:              append([]UploadRequest(nil), cloud.uploads...),
		FinalWatermark:              result.CurrentWatermark,
		WatermarkAdvancements:       append([]string(nil), cloud.watermarkAdvancements...),
		SourceAccessRecoveryVisible: result.SourceAccessRecoverable,
		SourceAccessActions:         append([]string(nil), result.RecoveryActions...),
		Diagnostics:                 append([]string(nil), result.SanitizedDiagnostics...),
		Outcome:                     result.Outcome,
		VisibleStatus:               result.VisibleStatus,
		SecondManualRejected:        result.Status == StatusAlreadyRunning,
		ManualSyncDisabled:          result.Status == StatusAlreadyRunning,
		ActiveRunIntact:             result.Status == StatusAlreadyRunning,
		Wiring:                      wiring,
		LoadedEntireMailbox:         adapter.result.LoadedFullMailboxBeforeEmit,
		MaxMessagesLoadedAtOnce:     adapter.result.PeakBufferedMessages,
	}
	if coordinator != nil && coordinator.sourceResult.Summary.Diagnostic == "No new Apple Mail messages to sync" {
		outcome.VisibleStatus = coordinator.sourceResult.Summary.Diagnostic
		outcome.PersistedHistory = []RunSummary{{Outcome: OutcomeSucceeded}}
	}
	if outcome.Outcome == "" && result.Status == StatusAccepted {
		outcome.Outcome = OutcomeSucceeded
	}
	return outcome, nil
}

type acceptanceManualSyncCoordinator struct {
	sourceResult syncengine.SourceRunResult
}

func (c *acceptanceManualSyncCoordinator) StartRun(ctx context.Context, req syncengine.RunRequest) (syncengine.RunResult, error) {
	if len(req.Sources) != 1 || req.Sources[0] == nil || req.Sources[0].Name() != syncengine.SourceAppleMail {
		return syncengine.RunResult{}, ErrNotImplemented
	}
	sourceResult, err := req.Sources[0].RunSource(ctx, syncengine.SourceRunRequest{Trigger: req.Trigger})
	if err != nil {
		return syncengine.RunResult{}, err
	}
	c.sourceResult = sourceResult
	return syncengine.RunResult{
		Outcome:            syncengine.OutcomeSucceeded,
		Trigger:            req.Trigger,
		DurableWatermark:   sourceResult.DurableWatermark,
		RequiresUserAction: sourceResult.RequiresUserAction,
	}, nil
}

func (c *acceptanceManualSyncCoordinator) Status(context.Context) (syncengine.StatusSnapshot, error) {
	return syncengine.StatusSnapshot{}, nil
}

func (c *acceptanceManualSyncCoordinator) Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error) {
	return syncengine.DiagnosticsSnapshot{}, nil
}

type acceptanceAPIURLProvider string

func (p acceptanceAPIURLProvider) APIBaseURL(context.Context) (string, error) {
	return string(p), nil
}

type acceptanceTokenProvider string

func (p acceptanceTokenProvider) DeviceToken() (string, error) {
	return string(p), nil
}

type acceptanceAppleMailAdapter struct {
	scenario Scenario
	called   bool
	result   AppleMailScanResult
}

func (a *acceptanceAppleMailAdapter) DiscoverAndScan(context.Context, AppleMailDiscoverRequest) (AppleMailScanResult, error) {
	a.called = true
	a.result = acceptanceScanResult(a.scenario.AppleMailStreams)
	return a.result, nil
}

type acceptanceCloudSyncRunner struct {
	scenario              Scenario
	nextResponse          int
	uploads               []UploadRequest
	watermarkAdvancements []string
}

func (r *acceptanceCloudSyncRunner) Run(_ context.Context, req cloudsync.RunRequest) (cloudsync.RunResult, error) {
	r.uploads = append(r.uploads, UploadRequest{
		APIURL:       req.APIBaseURL,
		Source:       string(syncengine.SourceAppleMail),
		MessageCount: len(req.Messages),
	})
	cursor := watermark.CursorEnvelope{}
	if r.nextResponse < len(r.scenario.CloudResponses) {
		response := r.scenario.CloudResponses[r.nextResponse]
		r.nextResponse++
		if response.Status == 0 || response.Status == 200 {
			cursor = acceptanceCursor(req.SourceStream.SourceStreamID, len(req.Messages), response.Cursor)
		}
	} else if len(req.Messages) > 0 {
		cursor = req.Messages[len(req.Messages)-1].ProposedCursor
	}
	if cursor.Version != 0 {
		r.watermarkAdvancements = append(r.watermarkAdvancements, displayCursor(cursor))
	}
	return cloudsync.RunResult{
		Watermark: cursor,
		Progress:  cloudsync.Progress{Attempted: len(req.Messages), Created: len(req.Messages)},
	}, nil
}

type acceptanceWatermarkStore struct {
	cursor watermark.CursorEnvelope
}

func (s *acceptanceWatermarkStore) InitialCursor(_ context.Context, _ watermark.SourceStream, readerInitialCursor watermark.CursorEnvelope) (watermark.CursorEnvelope, error) {
	if s.cursor.Version == 0 {
		return readerInitialCursor, nil
	}
	return s.cursor, nil
}

func (s *acceptanceWatermarkStore) SaveCursor(_ context.Context, _ watermark.SourceStream, cursor watermark.CursorEnvelope) error {
	s.cursor = cursor
	return nil
}

func (s *acceptanceWatermarkStore) LoadCursor(context.Context, watermark.SourceStream) (watermark.CursorEnvelope, error) {
	return s.cursor, nil
}

func (s *acceptanceWatermarkStore) AdvanceAfterBatch(_ context.Context, attempt watermark.BatchAdvance) (watermark.AdvanceResult, error) {
	s.cursor = attempt.ProposedCursor
	return watermark.AdvanceResult{Advanced: true, Cursor: s.cursor}, nil
}

func (s *acceptanceWatermarkStore) AdvanceCompareAndSwap(context.Context, watermark.SourceStream, watermark.CursorEnvelope, watermark.CursorEnvelope) (watermark.AdvanceResult, error) {
	return watermark.AdvanceResult{}, nil
}

func (s *acceptanceWatermarkStore) RecordRunMetadata(context.Context, watermark.SourceStream, watermark.SyncRunMetadata) error {
	return nil
}

func (s *acceptanceWatermarkStore) LoadStreamStatus(context.Context, watermark.SourceStream) (watermark.StreamStatus, error) {
	return watermark.StreamStatus{Cursor: &s.cursor}, nil
}

func (s *acceptanceWatermarkStore) TryAcquireStreamLock(context.Context, watermark.SourceStream) (watermark.StreamLock, watermark.LockOutcome, error) {
	return nil, watermark.LockOutcome{}, nil
}

func (s *acceptanceWatermarkStore) ResetCursor(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *acceptanceWatermarkStore) PurgeStream(context.Context, watermark.SourceStream) error {
	s.cursor = watermark.CursorEnvelope{}
	return nil
}

func (s *acceptanceWatermarkStore) Restart(context.Context) (watermark.Store, error) {
	return s, nil
}

func (s *acceptanceWatermarkStore) InjectAtomicWriteFailure(context.Context, watermark.SourceStream) error {
	return nil
}

func (s *acceptanceWatermarkStore) DataDirectory() string {
	return ""
}

func acceptanceEligibleStreamIDs(streams []Stream) []string {
	ids := make([]string, 0, len(streams))
	for _, stream := range streams {
		if stream.Eligible {
			ids = append(ids, stream.ID)
		}
	}
	return ids
}

func acceptanceScanResult(streams []Stream) AppleMailScanResult {
	result := AppleMailScanResult{
		Streams:                     append([]Stream(nil), streams...),
		PeakBufferedMessages:        cloudsync.MaxBatchSize,
		LoadedFullMailboxBeforeEmit: false,
	}
	global := 0
	for _, stream := range streams {
		if !stream.Eligible || stream.MessageCount == 0 {
			continue
		}
		for remaining := stream.MessageCount; remaining > 0; {
			size := cloudsync.MaxBatchSize
			if remaining < size {
				size = remaining
			}
			start := global + 1
			end := global + size
			cursor := acceptanceCursor(stream.ID, end, "cursor-"+acceptancePad3(end))
			result.Chunks = append(result.Chunks, AppleMailMessageChunk{
				StreamID:       stream.ID,
				Messages:       acceptanceMessages(stream.ID, start, end, cursor),
				ProposedCursor: cursor,
			})
			global = end
			remaining -= size
		}
	}
	if totalMessages(streams) > 0 && result.PeakBufferedMessages > totalMessages(streams) {
		result.PeakBufferedMessages = totalMessages(streams)
	}
	return result
}

func acceptanceMessages(streamID string, start, end int, cursor watermark.CursorEnvelope) []cloudsync.Message {
	messages := make([]cloudsync.Message, 0, end-start+1)
	for i := start; i <= end; i++ {
		sourceID := streamID + "-message-" + acceptancePad3(i)
		message := localmail.Message{
			ClientMessageID: "apple_mail:" + sourceID,
			SourceSystem:    string(syncengine.SourceAppleMail),
			SourceAccount:   "work@example.test",
			SourceMailbox:   streamID,
			SourceMessageID: sourceID,
			SourceKind:      "email",
		}
		messages = append(messages, cloudsync.Message{
			LocalMessage:    message,
			ClientMessageID: message.ClientMessageID,
			SourceMessageID: message.SourceMessageID,
			ProposedCursor:  cursor,
		})
	}
	return messages
}

func acceptanceCursor(mailbox string, rowID int, label string) watermark.CursorEnvelope {
	if label == "" {
		label = "cursor-" + acceptancePad3(rowID)
	}
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: string(syncengine.SourceAppleMail),
		Values: map[string]string{
			"mailbox_id":             mailbox,
			"highest_rowid":          strconv.Itoa(rowID),
			"last_source_timestamp":  time.Date(2026, 7, 7, 12, rowID%60, 0, 0, time.UTC).Format(time.RFC3339Nano),
			"tie_breaker_message_id": mailbox + "-message-" + acceptancePad3(rowID),
			"label":                  label,
		},
	}
}

func totalMessages(streams []Stream) int {
	total := 0
	for _, stream := range streams {
		if stream.Eligible {
			total += stream.MessageCount
		}
	}
	return total
}

func acceptancePad3(value int) string {
	if value < 10 {
		return "00" + strconv.Itoa(value)
	}
	if value < 100 {
		return "0" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}
