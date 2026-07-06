package applemail

import (
	"time"

	"salesdeal/client/internal/localmail"
)

// ProbeRequest scopes a compatibility probe to one Apple Mail root.
// Root is explicit for fixture and controlled scans; an empty Root is resolved
// by the adapter's configured default root policy.
type ProbeRequest struct {
	Root string
}

// ProbeReport is the compatibility and eligibility result for one Mail root.
// Diagnostics must be privacy-safe and must not include local paths, body text,
// raw headers, tokens, or pairing codes.
type ProbeReport struct {
	Supported       bool
	EligibleForScan bool
	Status          string
	SchemaDetector  string
	Diagnostics     []string
}

// ScanRequest scopes one read-only scan of a supported Apple Mail root.
// BatchSize is capped by the implementation at the ingestion limit of 100.
type ScanRequest struct {
	Root      string
	BatchSize int
}

// DiscoverRequest selects the Mail root before scanning. OverrideRoot takes
// precedence over DefaultRoot and over the user's default Library/Mail path.
type DiscoverRequest struct {
	DefaultRoot  string
	OverrideRoot string
	BatchSize    int
}

// ScanResult contains the adapter-produced store, chunk cursor proposals,
// read-only access evidence, recoverable failure details, and sanitized
// diagnostics. Cursor persistence is outside this boundary.
type ScanResult struct {
	Store                       localmail.AppleMailStore
	Messages                    []localmail.Message
	Chunks                      []RecordChunk
	ChunkCursorProposals        []localmail.AppleMailCursor
	CursorProposal              localmail.AppleMailCursor
	WatermarkAdvanced           bool
	Recoverable                 bool
	ErrorKind                   string
	Diagnostics                 []string
	AccessTrace                 AccessTrace
	ScannedMailboxIDs           []string
	PeakBufferedMessages        int
	LoadedFullMailboxBeforeEmit bool
	Metadata                    ScanMetadata
	VisitedRoot                 string
}

// RecordChunk is one bounded group of Apple Mail records paired with a cursor
// proposal by position in ScanResult.ChunkCursorProposals.
type RecordChunk struct {
	Records []localmail.AppleMailRecord
}

// AccessTrace records whether the adapter attempted only local read-only
// operations during probe and scan.
type AccessTrace struct {
	SQLiteReadOnly             bool
	MessageFilesReadOnly       bool
	WriteOperations            []string
	AppleMailAutomationInvoked bool
	NetworkFetches             int
}

// ScanMetadata records aggregate scan counts. User-visible text belongs in
// sanitized diagnostics, not in this structure.
type ScanMetadata struct {
	Scanned int
	Emitted int
	Skipped int
}

// SyncChunkRequest describes one attempted upload chunk and proposed Apple Mail
// cursor advancement.
type SyncChunkRequest struct {
	Messages       []localmail.Message
	PreviousCursor localmail.AppleMailCursor
	ProposedCursor localmail.AppleMailCursor
	Cloud          CloudOutcome
}

// CloudOutcome is the cloud ingestion result shape needed by the adapter sync
// seam before durable cursor advancement can be decided.
type CloudOutcome struct {
	ItemResults []ItemResult
	RequestErr  error
}

// ItemResult maps one uploaded Apple Mail source message to a cloud outcome.
type ItemResult struct {
	SourceMessageID string
	Result          string
}

// SyncChunkResult reports the durable cursor observed after applying one chunk
// outcome.
type SyncChunkResult struct {
	WatermarkAdvanced bool
	Cursor            localmail.AppleMailCursor
}

// MailRoot identifies a candidate Apple Mail root and the version folders
// discovered beneath it. Folder names are hints only.
type MailRoot struct {
	Path           string
	VersionFolders []string
}

// SchemaReport describes the selected schema support decision for a Mail root.
type SchemaReport struct {
	Supported      bool
	Status         string
	DetectorName   string
	MissingColumns []string
	Diagnostics    []string
}

// ExtractRequest scopes schema-backed extraction from a supported Mail root.
type ExtractRequest struct {
	Root       MailRoot
	SchemaName string
	BatchSize  int
}

// MessageFileRequest describes one local Apple Mail message-file read.
type MessageFileRequest struct {
	Path            string
	SourceMailbox   string
	SourceMessageID string
}

// MessageFileResult is the local-only body and header content extracted from a
// message file.
type MessageFileResult struct {
	BodyText    string
	BodyHTML    string
	RawHeaders  map[string]string
	Diagnostics []string
}

// ChunkPlanRequest describes the ordered records that need bounded chunking and
// cursor proposals.
type ChunkPlanRequest struct {
	Records   []localmail.AppleMailRecord
	BatchSize int
}

// ChunkPlanResult contains bounded record chunks and one cursor proposal per
// chunk.
type ChunkPlanResult struct {
	Chunks               []RecordChunk
	ChunkCursorProposals []localmail.AppleMailCursor
	PeakBufferedMessages int
}

// Clock exists for implementation phases that need deterministic timestamps
// without coupling the adapter to wall-clock time.
type Clock interface {
	Now() time.Time
}
