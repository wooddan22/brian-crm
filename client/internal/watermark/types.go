package watermark

import "time"

// SourceStream identifies one durable local sync stream. The full key
// (source system, source account, and source stream ID) scopes every cursor,
// quarantine, metadata, lock, reset, and purge operation.
type SourceStream struct {
	SourceSystem   string
	SourceAccount  string
	SourceStreamID string
}

// CursorEnvelope is the versioned, source-specific cursor payload persisted
// for a stream. Values holds the source cursor fields; Malformed is accepted
// only by tests that need to exercise recoverable local state corruption.
type CursorEnvelope struct {
	Version      int
	SourceSystem string
	Values       map[string]string
	Malformed    bool
}

// ItemResultStatus classifies a cloud ingestion result for one source item.
type ItemResultStatus string

const (
	ItemResultCreated   ItemResultStatus = "created"
	ItemResultDuplicate ItemResultStatus = "duplicate"
	ItemResultInvalid   ItemResultStatus = "invalid"
	ItemResultError     ItemResultStatus = "error"
	ItemResultUnknown   ItemResultStatus = "unknown"
)

// ItemResult records the cloud outcome for one source message in a proposed
// cursor advancement batch.
type ItemResult struct {
	SourceMessageID string
	Result          ItemResultStatus
}

// QuarantineRecord is the durable diagnostic record required before an
// item-level invalid message may be skipped by cursor advancement.
type QuarantineRecord struct {
	SourceMessageID   string
	SourceIdentity    string
	ValidationDetails string
	Diagnostics       string
}

// SyncRunMetadata records sync-run status separately from cursor JSON.
// Diagnostic text must be sanitized before it reaches this type.
type SyncRunMetadata struct {
	LastStartedAt    time.Time
	LastFinishedAt   time.Time
	LastSuccessfulAt time.Time
	CreatedCount     int
	DuplicateCount   int
	InvalidCount     int
	QuarantinedCount int
	ErrorCount       int
	LastError        string
}

// IsZero reports whether no sync-run metadata has been recorded.
func (m SyncRunMetadata) IsZero() bool {
	return m.LastStartedAt.IsZero() &&
		m.LastFinishedAt.IsZero() &&
		m.LastSuccessfulAt.IsZero() &&
		m.CreatedCount == 0 &&
		m.DuplicateCount == 0 &&
		m.InvalidCount == 0 &&
		m.QuarantinedCount == 0 &&
		m.ErrorCount == 0 &&
		m.LastError == ""
}

// BatchAdvance describes one atomic attempt to move a stream from an expected
// cursor to a proposed cursor after cloud results are known.
type BatchAdvance struct {
	Stream         SourceStream
	ExpectedCursor CursorEnvelope
	ProposedCursor CursorEnvelope
	ItemResults    []ItemResult
	Quarantines    []QuarantineRecord
	Metadata       SyncRunMetadata
	RequestErr     error
	TimedOut       bool
}

// AdvanceResult reports whether a cursor advancement changed durable state or
// was rejected because the expected cursor was stale.
type AdvanceResult struct {
	Advanced bool
	Conflict bool
	Cursor   CursorEnvelope
}

// StreamStatus is the diagnostic view of one source stream.
type StreamStatus struct {
	Cursor      *CursorEnvelope
	Quarantines []QuarantineRecord
	Metadata    SyncRunMetadata
	Diagnostics []string
}

// LockOutcome reports whether a stream run lock was acquired or withheld
// before scanning or uploading could begin.
type LockOutcome struct {
	Acquired bool
	Delayed  bool
	Scanned  bool
	Uploaded bool
}
