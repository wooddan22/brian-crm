package cloudsync

import (
	"context"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

const (
	DefaultBatchSize = 100
	MaxBatchSize     = 100
	DefaultAttempts  = 3
)

type ConnectionState string

const (
	ConnectionStateUnknown      ConnectionState = "unknown"
	ConnectionStateConnected    ConnectionState = "connected"
	ConnectionStateUnauthorized ConnectionState = "unauthorized"
	ConnectionStateNotPaired    ConnectionState = "not_paired"
	ConnectionStateUnreachable  ConnectionState = "unreachable"
)

type RunState string

const (
	RunStatePending      RunState = "pending"
	RunStateUploading    RunState = "uploading"
	RunStateRetrying     RunState = "retrying"
	RunStateSucceeded    RunState = "succeeded"
	RunStateFailed       RunState = "failed"
	RunStateUnauthorized RunState = "unauthorized"
)

// Client coordinates normalized local messages, authenticated cloud upload,
// retry policy, result verification, progress, and durable watermark updates.
type Client struct {
	Config Config
}

// Config contains the external boundaries used by the cloud sync coordinator.
// Implementations must prefer explicit fields here over package-level globals.
type Config struct {
	APIBaseURL         string
	BatchSize          int
	MaxAttempts        int
	TokenProvider      TokenProvider
	Transport          BatchTransport
	RetryPolicy        RetryPolicy
	WatermarkStore     watermark.Store
	ProgressReporter   ProgressReporter
	DiagnosticRecorder DiagnosticRecorder
}

// TokenProvider supplies the device bearer token used for cloud uploads.
type TokenProvider interface {
	DeviceToken() (string, error)
}

// BatchTransport sends exactly one already-bounded batch to the ingestion API.
type BatchTransport interface {
	UploadBatch(context.Context, UploadBatchRequest) (UploadBatchResponse, error)
}

// RetryPolicy exposes retry classification and deterministic delay computation
// without requiring tests to sleep.
type RetryPolicy interface {
	IsRetryable(BatchFailure) bool
	BackoffSchedule(totalAttempts int) ([]time.Duration, error)
}

// ProgressReporter receives sanitized run/source-stream progress snapshots.
type ProgressReporter interface {
	ReportProgress(context.Context, Progress) error
}

// DiagnosticRecorder receives sanitized diagnostic strings that may be shown or
// stored outside the coordinator.
type DiagnosticRecorder interface {
	RecordDiagnostic(context.Context, string) error
}

// RunRequest describes one source-stream upload run.
type RunRequest struct {
	APIBaseURL      string
	DeviceToken     string
	BatchSize       int
	SourceStream    watermark.SourceStream
	InitialCursor   watermark.CursorEnvelope
	Messages        []Message
	ResponseScript  []ScriptedBatchResponse
	QuarantineFails bool
}

// RunResult is the observable outcome of a cloud sync run.
type RunResult struct {
	Requests                []UploadBatchRequest
	Backoffs                []time.Duration
	Progress                Progress
	Watermark               watermark.CursorEnvelope
	ConnectionState         ConnectionState
	RequiresUserAction      bool
	Quarantines             []watermark.QuarantineRecord
	PendingSourceMessageIDs []string
	Diagnostics             []string
}

// Message is the coordinator's normalized upload item plus its proposed cursor.
type Message struct {
	LocalMessage    localmail.Message
	ClientMessageID string
	SourceMessageID string
	ProposedCursor  watermark.CursorEnvelope
}

// UploadBatchRequest is the transport-facing request for one HTTP batch.
type UploadBatchRequest struct {
	APIBaseURL          string
	AuthorizationBearer string
	SourceStream        watermark.SourceStream
	Messages            []Message
	PayloadFingerprint  string
}

// UploadBatchResponse is the transport-facing response for one HTTP batch.
type UploadBatchResponse struct {
	StatusCode int
	Results    []ItemResult
	Body       string
	TimedOut   bool
}

// ScriptedBatchResponse is a scaffold-only acceptance hook for deterministic
// transport outcomes. Production implementations may ignore it.
type ScriptedBatchResponse struct {
	StatusCode int
	Results    []ItemResult
	Body       string
	Err        error
	TimedOut   bool
}

// ItemResult is the client-side projection of one ingestion API item result.
type ItemResult struct {
	ClientMessageID string
	SourceMessageID string
	Status          api.UploadStatus
	Diagnostics     string
}

// BatchFailure describes a request-level failure before item results are safe
// to use for cursor advancement.
type BatchFailure struct {
	StatusCode int
	Err        error
	TimedOut   bool
	Malformed  bool
}

// Progress is the sanitized per-run/source-stream status snapshot.
type Progress struct {
	SourceStream   string
	State          RunState
	Attempted      int
	Created        int
	Duplicate      int
	Invalid        int
	Quarantined    int
	Error          int
	RetriedBatches int
	LastError      string
}

// VerifiedBatch reports whether one upload batch is safe for durable progress.
type VerifiedBatch struct {
	Safe        bool
	ItemResults []watermark.ItemResult
	Quarantines []watermark.QuarantineRecord
	Progress    Progress
	Error       error
}
