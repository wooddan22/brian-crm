package manualsync

import (
	"fmt"
	"time"
)

// Scenario is the acceptance-facing Manual Sync input. It describes only
// observable app, source, cloud, progress, and cancellation facts.
type Scenario struct {
	APIURL               string
	PairingToken         string
	AppleMailAccess      AccessState
	InitialWatermark     string
	AppleMailStreams     []Stream
	StreamFailures       map[string]FailureKind
	CloudResponses       []CloudResponse
	ProductionBoot       bool
	ManualSyncClicked    bool
	ActiveRun            bool
	DiagnosticInputs     []string
	ProgressScript       []ProgressEvent
	LoadPersistedHistory bool
	ExistingHistory      []RunSummary
	CancelAfterBatch     int
}

// OutcomeRecord is the acceptance-facing projection of all observable Manual
// Sync effects. Diagnostic fields must contain sanitized text only.
type OutcomeRecord struct {
	RunStarted                  bool
	Trigger                     Trigger
	LocalScanStarted            bool
	Blockers                    []Blocker
	AttemptedStreamIDs          []string
	RequiredSelection           bool
	UploadRequests              []UploadRequest
	FinalWatermark              string
	WatermarkAdvancements       []string
	SourceAccessRecoveryVisible bool
	SourceAccessActions         []string
	Diagnostics                 []string
	Wiring                      Wiring
	Outcome                     Outcome
	SafeProgressPreserved       bool
	DeviceUnauthorized          bool
	RequiresUserAction          bool
	RetryAttempts               []time.Duration
	BoundedRetryPolicyUsed      bool
	RetryEligibleWork           []string
	VisibleStatus               string
	SecondManualRejected        bool
	ManualSyncDisabled          bool
	ActiveRunIntact             bool
	PersistedHistory            []RunSummary
	ProgressEvents              []ProgressEvent
	LoadedEntireMailbox         bool
	MaxMessagesLoadedAtOnce     int
	CancellationObserved        bool
	ScansAfterCancellation      int
	UploadsAfterCancellation    int
	OverlappedWatermarkWork     bool
}

// LatestProgress returns the newest visible progress event, or an empty event
// when a run has not emitted progress.
func (outcome OutcomeRecord) LatestProgress() ProgressEvent {
	if len(outcome.ProgressEvents) == 0 {
		return ProgressEvent{}
	}
	return outcome.ProgressEvents[len(outcome.ProgressEvents)-1]
}

// LatestHistory returns the newest persisted run summary, or an empty summary
// when no history has been persisted.
func (outcome OutcomeRecord) LatestHistory() RunSummary {
	if len(outcome.PersistedHistory) == 0 {
		return RunSummary{}
	}
	return outcome.PersistedHistory[len(outcome.PersistedHistory)-1]
}

// AllDiagnosticSurfaces returns every diagnostic string that could be shown,
// logged, or persisted by Manual Sync.
func (outcome OutcomeRecord) AllDiagnosticSurfaces() []string {
	surfaces := append([]string{}, outcome.Diagnostics...)
	surfaces = append(surfaces, outcome.VisibleStatus)
	for _, event := range outcome.ProgressEvents {
		surfaces = append(surfaces, event.Status, event.LatestError)
	}
	for _, summary := range outcome.PersistedHistory {
		surfaces = append(surfaces, summary.SanitizedErrors...)
	}
	return surfaces
}

// Stream describes one discovered Apple Mail stream and whether it is eligible
// for the default Manual Sync scope.
type Stream struct {
	ID           string
	Eligible     bool
	MessageCount int
}

// UploadRequest records one observable cloud upload attempt.
type UploadRequest struct {
	APIURL       string
	Source       string
	MessageCount int
}

// CloudResponse scripts one upload batch outcome for acceptance and phase
// tests. Production code observes equivalent facts from the cloud sync client.
type CloudResponse struct {
	Status            int
	Cursor            string
	RetryableFailure  FailureKind
	Failed            bool
	TimedOut          bool
	Malformed         bool
	UnsafeItemResults bool
}

func (response CloudResponse) String() string {
	switch {
	case response.Status != 0:
		return fmt.Sprintf("status-%d", response.Status)
	case response.Failed:
		return "failed"
	case response.TimedOut:
		return "timed-out"
	case response.Malformed:
		return "malformed"
	case response.UnsafeItemResults:
		return "unsafe-item-results"
	default:
		return "safe"
	}
}

// Wiring reports the production seams used to build a Manual Sync run.
type Wiring struct {
	SourceRunnerFactory string
	AppleMailAdapter    string
	CloudSyncClient     string
	APIURLConfig        string
	TokenStore          string
	WatermarkStore      string
}

// RunSummary is the bounded persisted diagnostic view for one Manual Sync run.
type RunSummary struct {
	ID                 string
	StartedAt          time.Time
	EndedAt            time.Time
	Outcome            Outcome
	SourceSummaries    []StreamSummary
	AttemptedCount     int
	CreatedCount       int
	DuplicateCount     int
	InvalidCount       int
	QuarantinedCount   int
	ErrorCount         int
	Watermark          string
	RetryEligibleCount int
	SanitizedErrors    []string
}

// StreamSummary is the per-stream persisted diagnostic view.
type StreamSummary struct {
	ID             string
	AttemptedCount int
}

// ProgressEvent is the compact app-visible Manual Sync status snapshot.
type ProgressEvent struct {
	Status           string
	StreamContext    string
	AttemptedCount   int
	CreatedCount     int
	DuplicateCount   int
	InvalidCount     int
	QuarantinedCount int
	ErrorCount       int
	LatestError      string
}

type AccessState string
type Blocker string
type Trigger string
type Outcome string
type FailureKind string
type Status string

const (
	AccessReady                 AccessState = "ready"
	AccessMissingFullDiskAccess AccessState = "missing_full_disk_access"
	AccessUnsupportedLayout     AccessState = "unsupported_layout"

	BlockerMissingAPIURL       Blocker = "missing_api_url"
	BlockerMissingPairingToken Blocker = "missing_pairing_token"
	BlockerSourceAccess        Blocker = "source_access"
	BlockerActiveRun           Blocker = "active_run"

	TriggerManual Trigger = "manual"

	OutcomeSucceeded      Outcome = "succeeded"
	OutcomePartialFailure Outcome = "partial_failure"
	OutcomeCanceled       Outcome = "canceled"

	FailureStreamLocal FailureKind = "stream_local"
	FailureNetwork     FailureKind = "network"
	FailureTimeout     FailureKind = "timeout"
	FailureHTTP429     FailureKind = "http_429"
	FailureHTTP503     FailureKind = "http_503"

	StatusBlocked              Status = "blocked"
	StatusAlreadyRunning       Status = "already_running"
	StatusSourceAccessRecovery Status = "source_access_recovery"
	StatusAccepted             Status = "accepted"
)
