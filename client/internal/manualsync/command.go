package manualsync

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
	"salesdeal/client/internal/watermark"
)

var manualSyncPathPattern = regexp.MustCompile(`(?:/Users/[^ \n\r\t]+|[A-Za-z]:\\[^ \n\r\t]+)`)

// Command runs the desktop Manual Sync action from the app-shell boundary.
// Implementations must complete readiness gates before any scan or upload work.
type Command struct {
	Deps CommandDependencies
}

// CommandDependencies are the external seams required by the Manual Sync
// command boundary.
type CommandDependencies struct {
	Readiness      ReadinessChecker
	Coordinator    SyncCoordinator
	SourceRunner   syncengine.SourceRunner
	StatusRecorder StatusRecorder
}

// ReadinessChecker evaluates Manual Sync prerequisites without scanning local
// sources or uploading messages.
type ReadinessChecker interface {
	CheckReadiness(context.Context, Request) (ReadinessResult, error)
}

// SyncCoordinator admits a Manual Sync run and prevents overlaps.
type SyncCoordinator interface {
	StartRun(context.Context, syncengine.RunRequest) (syncengine.RunResult, error)
	Status(context.Context) (syncengine.StatusSnapshot, error)
	Diagnostics(context.Context) (syncengine.DiagnosticsSnapshot, error)
}

// StatusRecorder persists sanitized Manual Sync progress and history.
type StatusRecorder interface {
	RecordProgress(context.Context, ProgressEvent) error
	RecordRunSummary(context.Context, RunSummary) error
}

// Request describes one user-initiated Manual Sync command.
type Request struct {
	APIURL           string
	DeviceToken      string
	SourceAccess     AccessState
	ActiveRun        bool
	CurrentWatermark string
	DiagnosticInputs []string
}

// ReadinessResult reports whether Manual Sync may proceed.
type ReadinessResult struct {
	Ready                   bool
	Blockers                []Blocker
	RecoveryActions         []string
	SanitizedDiagnostics    []string
	CurrentWatermark        string
	SourceAccessRecoverable bool
}

// Result is the app-shell result for one Manual Sync command.
type Result struct {
	Status                  Status
	Outcome                 Outcome
	VisibleStatus           string
	Progress                ProgressEvent
	History                 RunSummary
	RequiresAction          bool
	Blockers                []Blocker
	RecoveryActions         []string
	SanitizedDiagnostics    []string
	CurrentWatermark        string
	RunStarted              bool
	Rejected                bool
	SourceAccessRecoverable bool
	DeviceUnauthorized      bool
	RetryEligibleWork       []string
}

// NewCommand returns a scaffold command with explicit dependencies.
func NewCommand(deps CommandDependencies) Command {
	return Command{Deps: deps}
}

// Run executes the Manual Sync command contract.
func (c Command) Run(ctx context.Context, req Request) (Result, error) {
	checker := c.Deps.Readiness
	if checker == nil {
		checker = DefaultReadinessChecker{}
	}
	readiness, err := checker.CheckReadiness(ctx, req)
	if err != nil {
		return Result{}, err
	}
	if !readiness.Ready {
		status := StatusBlocked
		visible := "Manual Sync blocked"
		if containsBlocker(readiness.Blockers, BlockerActiveRun) {
			status = StatusAlreadyRunning
			visible = "Manual Sync already running"
		} else if readiness.SourceAccessRecoverable {
			status = StatusSourceAccessRecovery
			visible = "Apple Mail access needs attention"
		}
		for _, diagnostic := range readiness.SanitizedDiagnostics {
			if err := recordManualDiagnostic(ctx, c.Deps.StatusRecorder, diagnostic); err != nil {
				return Result{}, err
			}
		}
		return Result{
			Status:                  status,
			VisibleStatus:           visible,
			Blockers:                append([]Blocker(nil), readiness.Blockers...),
			RecoveryActions:         append([]string(nil), readiness.RecoveryActions...),
			SanitizedDiagnostics:    append([]string(nil), readiness.SanitizedDiagnostics...),
			CurrentWatermark:        readiness.CurrentWatermark,
			Rejected:                true,
			RequiresAction:          readiness.SourceAccessRecoverable,
			SourceAccessRecoverable: readiness.SourceAccessRecoverable,
		}, nil
	}
	if c.Deps.Coordinator == nil {
		return Result{}, ErrNotImplemented
	}
	if c.Deps.SourceRunner == nil {
		return Result{}, ErrNotImplemented
	}
	runReq := syncengine.RunRequest{
		Trigger: syncengine.TriggerManual,
	}
	runReq.Sources = []syncengine.SourceRunner{c.Deps.SourceRunner}
	run, err := c.Deps.Coordinator.StartRun(ctx, runReq)
	if err != nil {
		return Result{}, err
	}
	if run.Rejected || run.Outcome == syncengine.OutcomeAlreadyRunning {
		return Result{
			Status:           StatusAlreadyRunning,
			VisibleStatus:    string(syncengine.VisibleAlreadyRunning),
			Blockers:         []Blocker{BlockerActiveRun},
			CurrentWatermark: readiness.CurrentWatermark,
			Rejected:         true,
		}, nil
	}
	watermark := run.DurableWatermark
	if watermark == "" {
		watermark = readiness.CurrentWatermark
	}
	summary := manualRunSummaryFromRun(run)
	if c.Deps.StatusRecorder != nil {
		if err := c.Deps.StatusRecorder.RecordRunSummary(ctx, summary); err != nil {
			return Result{}, err
		}
	}
	return Result{
		Status:             StatusAccepted,
		Outcome:            manualOutcomeFromSyncOutcome(run.Outcome),
		VisibleStatus:      "Manual Sync accepted",
		Progress:           manualProgressFromStatus(run.Status),
		History:            summary,
		CurrentWatermark:   watermark,
		RunStarted:         true,
		RequiresAction:     run.RequiresUserAction,
		DeviceUnauthorized: run.SharedBlocker == syncengine.BlockerUnauthorized,
		RetryEligibleWork:  append([]string(nil), run.RetryEligibleWork...),
	}, nil
}

// DefaultReadinessChecker evaluates command-local readiness without invoking
// source runners, local scans, or cloud upload work.
type DefaultReadinessChecker struct{}

func (DefaultReadinessChecker) CheckReadiness(_ context.Context, req Request) (ReadinessResult, error) {
	result := ReadinessResult{Ready: true, CurrentWatermark: req.CurrentWatermark}
	if strings.TrimSpace(req.APIURL) == "" {
		result.Blockers = append(result.Blockers, BlockerMissingAPIURL)
	}
	if strings.TrimSpace(req.DeviceToken) == "" {
		result.Blockers = append(result.Blockers, BlockerMissingPairingToken)
	}
	if req.SourceAccess != AccessReady {
		result.Blockers = append(result.Blockers, BlockerSourceAccess)
		result.SourceAccessRecoverable = true
		result.RecoveryActions = recoveryActionsFor(req.SourceAccess)
		result.SanitizedDiagnostics = append(result.SanitizedDiagnostics, sourceAccessDiagnosticFor(req.SourceAccess))
		for _, diagnostic := range req.DiagnosticInputs {
			sanitized := sanitizeDiagnostic(diagnostic, req.DeviceToken)
			if sanitized != "" {
				result.SanitizedDiagnostics = append(result.SanitizedDiagnostics, sanitized)
			}
		}
	}
	if req.ActiveRun {
		result.Blockers = append(result.Blockers, BlockerActiveRun)
	}
	if len(result.Blockers) > 0 {
		result.Ready = false
	}
	return result, nil
}

func recoveryActionsFor(access AccessState) []string {
	switch access {
	case AccessUnsupportedLayout:
		return []string{"Review Apple Mail source support guidance", "Retry after Apple Mail finishes updating"}
	default:
		return []string{"Open Full Disk Access settings", "Grant access to the Brian CRM desktop app", "Retry Manual Sync"}
	}
}

func sourceAccessDiagnosticFor(access AccessState) string {
	switch access {
	case AccessUnsupportedLayout:
		return "Apple Mail source layout is unsupported"
	case AccessMissingFullDiskAccess:
		return "Apple Mail requires Full Disk Access"
	default:
		return "Apple Mail source access is not ready"
	}
}

func sanitizeDiagnostic(input string, deviceToken string) string {
	sanitized := strings.TrimSpace(input)
	if sanitized == "" {
		return ""
	}
	sanitized = regexp.MustCompile(`(?i)Authorization:\s*Bearer\s+[A-Za-z0-9._~+/=-]+`).ReplaceAllString(sanitized, "[redacted-authorization]")
	if deviceToken != "" {
		sanitized = strings.ReplaceAll(sanitized, deviceToken, "[redacted-token]")
	}
	sanitized = manualSyncPathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	sanitized = strings.ReplaceAll(sanitized, "Envelope Index.sqlite", "[redacted-file]")
	return sanitized
}

func containsBlocker(blockers []Blocker, want Blocker) bool {
	for _, blocker := range blockers {
		if blocker == want {
			return true
		}
	}
	return false
}

func manualOutcomeFromSyncOutcome(outcome syncengine.Outcome) Outcome {
	switch outcome {
	case syncengine.OutcomePartialFailure:
		return OutcomePartialFailure
	case syncengine.OutcomeCanceled:
		return OutcomeCanceled
	default:
		return OutcomeSucceeded
	}
}

func manualRunSummaryFromRun(run syncengine.RunResult) RunSummary {
	startedAt := run.StartedAt
	endedAt := run.FinishedAt
	now := time.Now().UTC()
	if startedAt.IsZero() {
		startedAt = now
	}
	if endedAt.IsZero() {
		endedAt = now
	}
	summary := RunSummary{
		ID:                 manualRunSummaryID(run.Trigger, startedAt),
		StartedAt:          startedAt,
		EndedAt:            endedAt,
		Outcome:            manualOutcomeFromSyncOutcome(run.Outcome),
		AttemptedCount:     run.Status.Attempted,
		CreatedCount:       run.Status.Created,
		DuplicateCount:     run.Status.Duplicate,
		InvalidCount:       run.Status.Invalid,
		QuarantinedCount:   run.Status.Quarantined,
		ErrorCount:         run.Status.Errors,
		Watermark:          run.DurableWatermark,
		RetryEligibleCount: len(run.RetryEligibleWork),
	}
	for _, source := range run.SourceSummaries {
		id := strings.TrimSpace(string(source.Name))
		if id == "" {
			id = string(syncengine.SourceAppleMail)
		}
		summary.SourceSummaries = append(summary.SourceSummaries, StreamSummary{
			ID:             id,
			AttemptedCount: run.Status.Attempted,
		})
		if source.Diagnostic != "" {
			summary.SanitizedErrors = append(summary.SanitizedErrors, source.Diagnostic)
		}
	}
	if len(summary.SourceSummaries) == 0 {
		summary.SourceSummaries = []StreamSummary{{ID: string(syncengine.SourceAppleMail), AttemptedCount: run.Status.Attempted}}
	}
	return summary
}

func manualRunSummaryID(trigger syncengine.Trigger, startedAt time.Time) string {
	if trigger == "" {
		trigger = syncengine.TriggerManual
	}
	return string(trigger) + "-" + startedAt.UTC().Format("20060102T150405.000000000Z")
}

func manualProgressFromStatus(status syncengine.StatusSnapshot) ProgressEvent {
	return ProgressEvent{
		Status:           "Syncing Apple Mail",
		StreamContext:    string(status.ActiveSource),
		AttemptedCount:   status.Attempted,
		CreatedCount:     status.Created,
		DuplicateCount:   status.Duplicate,
		InvalidCount:     status.Invalid,
		QuarantinedCount: status.Quarantined,
		ErrorCount:       status.Errors,
		LatestError:      status.LatestError,
	}
}

// AppleMailSourceRunner adapts production Apple Mail scan/upload behavior to
// the syncengine SourceRunner contract.
type AppleMailSourceRunner struct {
	Deps AppleMailSourceDependencies
}

// AppleMailSourceDependencies are the production seams owned by the source
// runner. Tests may replace them with fakes during implementation phases.
type AppleMailSourceDependencies struct {
	Adapter          AppleMailAdapter
	CloudSync        CloudSyncRunner
	APIURLProvider   APIURLProvider
	TokenProvider    cloudsync.TokenProvider
	WatermarkStore   watermark.Store
	ProgressReporter StatusRecorder
}

// APIURLProvider supplies the configured cloud API URL at run time.
type APIURLProvider interface {
	APIBaseURL(context.Context) (string, error)
}

// AppleMailAdapter is the Apple Mail scan surface used by Manual Sync.
type AppleMailAdapter interface {
	DiscoverAndScan(context.Context, AppleMailDiscoverRequest) (AppleMailScanResult, error)
}

// AppleMailDiscoverRequest scopes default Apple Mail discovery for Manual Sync.
type AppleMailDiscoverRequest struct {
	DefaultRoot  string
	OverrideRoot string
	BatchSize    int
}

// AppleMailScanResult is the runner-facing projection of adapter scan output.
type AppleMailScanResult struct {
	Streams                     []Stream
	Chunks                      []AppleMailMessageChunk
	StreamFailures              map[string]FailureKind
	Diagnostics                 []string
	PeakBufferedMessages        int
	LoadedFullMailboxBeforeEmit bool
}

// AppleMailMessageChunk is one bounded adapter-produced group of normalized
// Apple Mail messages and the cursor proposal that becomes safe after upload.
type AppleMailMessageChunk struct {
	StreamID       string
	Messages       []cloudsync.Message
	ProposedCursor watermark.CursorEnvelope
}

// CloudSyncRunner uploads normalized source-stream messages and manages cloud
// retry, verification, and durable progress.
type CloudSyncRunner interface {
	Run(context.Context, cloudsync.RunRequest) (cloudsync.RunResult, error)
}

// NewAppleMailSourceRunner returns a scaffold Apple Mail source runner.
func NewAppleMailSourceRunner(deps AppleMailSourceDependencies) AppleMailSourceRunner {
	return AppleMailSourceRunner{Deps: deps}
}

// Name identifies this source for syncengine orchestration.
func (r AppleMailSourceRunner) Name() syncengine.SourceName {
	return syncengine.SourceAppleMail
}

// RunSource executes one Apple Mail source run.
func (r AppleMailSourceRunner) RunSource(ctx context.Context, _ syncengine.SourceRunRequest) (syncengine.SourceRunResult, error) {
	if r.Deps.Adapter == nil || r.Deps.CloudSync == nil || r.Deps.APIURLProvider == nil || r.Deps.TokenProvider == nil {
		return syncengine.SourceRunResult{}, ErrNotImplemented
	}

	apiURL, err := r.Deps.APIURLProvider.APIBaseURL(ctx)
	if err != nil {
		return syncengine.SourceRunResult{}, err
	}
	deviceToken, err := r.Deps.TokenProvider.DeviceToken()
	if err != nil {
		return syncengine.SourceRunResult{}, err
	}

	scan, err := r.Deps.Adapter.DiscoverAndScan(ctx, AppleMailDiscoverRequest{BatchSize: cloudsync.MaxBatchSize})
	if err != nil {
		return syncengine.SourceRunResult{}, err
	}

	result := syncengine.SourceRunResult{
		Summary: syncengine.SourceSummary{
			Name:   syncengine.SourceAppleMail,
			Status: syncengine.SourceSucceeded,
		},
	}
	eligible := eligibleStreamSet(scan.Streams)
	chunksByStream := chunksForEligibleStreams(scan.Chunks, eligible)
	if len(chunksByStream) == 0 {
		result.Summary.Diagnostic = "No new Apple Mail messages to sync"
		return result, nil
	}

	var latestWatermark watermark.CursorEnvelope
	safeProgress := false
	streamFailures := 0
	for _, stream := range scan.Streams {
		if !stream.Eligible {
			continue
		}
		if err := ctx.Err(); err != nil {
			return canceledAppleMailSourceResult(result, latestWatermark), nil
		}
		if scan.StreamFailures != nil && scan.StreamFailures[stream.ID] != "" {
			streamFailures++
			result.Errors++
			continue
		}
		for _, chunk := range chunksByStream[stream.ID] {
			if err := ctx.Err(); err != nil {
				return canceledAppleMailSourceResult(result, latestWatermark), nil
			}
			normalized := messagesWithChunkCursor(chunk)
			for _, batch := range splitCloudMessages(normalized, cloudsync.MaxBatchSize) {
				if err := ctx.Err(); err != nil {
					return canceledAppleMailSourceResult(result, latestWatermark), nil
				}
				sourceStream := sourceStreamForBatch(stream.ID, batch)
				initialCursor, err := r.initialCursor(ctx, sourceStream)
				if err != nil {
					return result, err
				}
				cloudResult, err := r.Deps.CloudSync.Run(ctx, cloudsync.RunRequest{
					APIBaseURL:    apiURL,
					DeviceToken:   deviceToken,
					BatchSize:     cloudsync.MaxBatchSize,
					SourceStream:  sourceStream,
					InitialCursor: initialCursor,
					Messages:      batch,
				})
				result.Attempted += cloudResult.Progress.Attempted
				result.Created += cloudResult.Progress.Created
				result.Duplicate += cloudResult.Progress.Duplicate
				result.Invalid += cloudResult.Progress.Invalid
				result.Quarantined += cloudResult.Progress.Quarantined
				result.Errors += cloudResult.Progress.Error
				result.RequiresUserAction = result.RequiresUserAction || cloudResult.RequiresUserAction
				result.RetryEligibleWork = append(result.RetryEligibleWork, cloudResult.PendingSourceMessageIDs...)
				if err := r.recordBatchProgress(ctx, stream.ID, sourceStream, result, cloudResult, err); err != nil {
					return result, err
				}
				if err != nil {
					if ctx.Err() != nil {
						if cloudBatchSucceeded(cloudResult) && cloudResult.Watermark.Version != 0 {
							latestWatermark = cloudResult.Watermark
						}
						return canceledAppleMailSourceResult(result, latestWatermark), nil
					}
					return failedAppleMailSourceResult(result, cloudResult, err, latestWatermark), nil
				}
				if unsafeCloudResult(cloudResult) {
					return failedAppleMailSourceResult(result, cloudResult, nil, latestWatermark), nil
				}
				if cloudBatchSucceeded(cloudResult) && cloudResult.Watermark.Version != 0 {
					latestWatermark = cloudResult.Watermark
					safeProgress = true
				}
			}
		}
	}
	if latestWatermark.Version != 0 {
		result.DurableWatermark = displayCursor(latestWatermark)
	}
	if streamFailures > 0 {
		if safeProgress {
			result.Summary.Status = syncengine.SourcePartialFailure
		} else {
			result.Summary.Status = syncengine.SourceFailed
		}
		result.Summary.Diagnostic = "one or more Apple Mail streams failed"
	}
	if scan.PeakBufferedMessages > 0 || scan.LoadedFullMailboxBeforeEmit {
		result.Summary.Diagnostic = streamingTelemetry(scan)
	}
	return result, nil
}

func (r AppleMailSourceRunner) recordBatchProgress(ctx context.Context, streamID string, sourceStream watermark.SourceStream, result syncengine.SourceRunResult, cloudResult cloudsync.RunResult, cloudErr error) error {
	if r.Deps.ProgressReporter == nil {
		return nil
	}
	latestError := cloudResult.Progress.LastError
	if latestError == "" && cloudErr != nil {
		latestError = cloudErr.Error()
	}
	context := strings.TrimSpace(cloudResult.Progress.SourceStream)
	if context == "" {
		context = strings.TrimSpace(sourceStream.SourceStreamID)
	}
	if context == "" {
		context = strings.TrimSpace(streamID)
	}
	return r.Deps.ProgressReporter.RecordProgress(ctx, ProgressEvent{
		Status:           "Syncing Apple Mail",
		StreamContext:    context,
		AttemptedCount:   result.Attempted,
		CreatedCount:     result.Created,
		DuplicateCount:   result.Duplicate,
		InvalidCount:     result.Invalid,
		QuarantinedCount: result.Quarantined,
		ErrorCount:       result.Errors,
		LatestError:      latestError,
	})
}

func cloudBatchSucceeded(result cloudsync.RunResult) bool {
	if result.Progress.State == cloudsync.RunStateSucceeded {
		return true
	}
	return result.Watermark.Version != 0 &&
		result.ConnectionState != cloudsync.ConnectionStateUnauthorized &&
		len(result.PendingSourceMessageIDs) == 0 &&
		result.Progress.Error == 0
}

func unsafeCloudResult(result cloudsync.RunResult) bool {
	return result.ConnectionState == cloudsync.ConnectionStateUnauthorized ||
		result.RequiresUserAction ||
		len(result.PendingSourceMessageIDs) > 0 ||
		result.Progress.State == cloudsync.RunStateFailed ||
		result.Progress.State == cloudsync.RunStateUnauthorized
}

func failedAppleMailSourceResult(result syncengine.SourceRunResult, cloudResult cloudsync.RunResult, err error, latestWatermark watermark.CursorEnvelope) syncengine.SourceRunResult {
	if latestWatermark.Version != 0 {
		result.DurableWatermark = displayCursor(latestWatermark)
	}
	if result.Created > 0 || result.Duplicate > 0 || result.Quarantined > 0 {
		result.Summary.Status = syncengine.SourcePartialFailure
	} else {
		result.Summary.Status = syncengine.SourceFailed
	}
	if cloudResult.ConnectionState == cloudsync.ConnectionStateUnauthorized || cloudResult.RequiresUserAction {
		result.SharedBlocker = syncengine.BlockerUnauthorized
		result.RequiresUserAction = true
	}
	if result.Summary.Diagnostic == "" {
		if err != nil {
			result.Summary.Diagnostic = cloudsync.SanitizeDiagnostic(err.Error())
		} else if cloudResult.Progress.LastError != "" {
			result.Summary.Diagnostic = cloudsync.SanitizeDiagnostic(cloudResult.Progress.LastError)
		} else {
			result.Summary.Diagnostic = "Apple Mail cloud upload failed"
		}
	}
	return result
}

func canceledAppleMailSourceResult(result syncengine.SourceRunResult, latestWatermark watermark.CursorEnvelope) syncengine.SourceRunResult {
	result.Summary.Status = syncengine.SourceCanceled
	result.Summary.Diagnostic = ""
	if latestWatermark.Version != 0 {
		result.DurableWatermark = displayCursor(latestWatermark)
	}
	return result
}

func (r AppleMailSourceRunner) initialCursor(ctx context.Context, stream watermark.SourceStream) (watermark.CursorEnvelope, error) {
	readerInitial := initialAppleMailCursor(stream)
	if r.Deps.WatermarkStore == nil {
		return readerInitial, nil
	}
	return r.Deps.WatermarkStore.InitialCursor(ctx, stream, readerInitial)
}

func eligibleStreamSet(streams []Stream) map[string]bool {
	eligible := make(map[string]bool, len(streams))
	for _, stream := range streams {
		if stream.Eligible {
			eligible[stream.ID] = true
		}
	}
	return eligible
}

func chunksForEligibleStreams(chunks []AppleMailMessageChunk, eligible map[string]bool) map[string][]AppleMailMessageChunk {
	out := make(map[string][]AppleMailMessageChunk)
	for _, chunk := range chunks {
		if !eligible[chunk.StreamID] || len(chunk.Messages) == 0 {
			continue
		}
		out[chunk.StreamID] = append(out[chunk.StreamID], chunk)
	}
	return out
}

func messagesWithChunkCursor(chunk AppleMailMessageChunk) []cloudsync.Message {
	messages := append([]cloudsync.Message(nil), chunk.Messages...)
	for i := range messages {
		if messages[i].ProposedCursor.Version == 0 {
			messages[i].ProposedCursor = chunk.ProposedCursor
		}
	}
	return messages
}

func splitCloudMessages(messages []cloudsync.Message, batchSize int) [][]cloudsync.Message {
	if batchSize <= 0 || batchSize > cloudsync.MaxBatchSize {
		batchSize = cloudsync.MaxBatchSize
	}
	batches := make([][]cloudsync.Message, 0, (len(messages)+batchSize-1)/batchSize)
	for start := 0; start < len(messages); start += batchSize {
		end := start + batchSize
		if end > len(messages) {
			end = len(messages)
		}
		batches = append(batches, append([]cloudsync.Message(nil), messages[start:end]...))
	}
	return batches
}

func sourceStreamForBatch(streamID string, messages []cloudsync.Message) watermark.SourceStream {
	stream := watermark.SourceStream{
		SourceSystem:   string(syncengine.SourceAppleMail),
		SourceAccount:  "default",
		SourceStreamID: strings.TrimSpace(streamID),
	}
	if len(messages) == 0 {
		return stream
	}
	message := messages[0].LocalMessage
	if strings.TrimSpace(message.SourceAccount) != "" {
		stream.SourceAccount = strings.TrimSpace(message.SourceAccount)
	}
	if strings.TrimSpace(message.SourceMailbox) != "" {
		stream.SourceStreamID = strings.TrimSpace(message.SourceMailbox)
	}
	return stream
}

func initialAppleMailCursor(stream watermark.SourceStream) watermark.CursorEnvelope {
	mailboxID := strings.TrimSpace(stream.SourceStreamID)
	if mailboxID == "" {
		mailboxID = "default"
	}
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: string(syncengine.SourceAppleMail),
		Values: map[string]string{
			"mailbox_id":             mailboxID,
			"highest_rowid":          "0",
			"last_source_timestamp":  time.Unix(0, 0).UTC().Format(time.RFC3339Nano),
			"tie_breaker_message_id": "initial",
			"label":                  "cursor-000",
		},
	}
}

func displayCursor(cursor watermark.CursorEnvelope) string {
	if cursor.Values != nil {
		if label := strings.TrimSpace(cursor.Values["label"]); label != "" {
			return label
		}
		if rowID := strings.TrimSpace(cursor.Values["highest_rowid"]); rowID != "" {
			return "cursor-" + rowID
		}
	}
	return strconv.Itoa(cursor.Version)
}

func streamingTelemetry(scan AppleMailScanResult) string {
	loaded := "false"
	if scan.LoadedFullMailboxBeforeEmit {
		loaded = "true"
	}
	return "Apple Mail streaming telemetry: peak_buffered_messages=" + strconv.Itoa(scan.PeakBufferedMessages) + " loaded_full_mailbox_before_emit=" + loaded
}
