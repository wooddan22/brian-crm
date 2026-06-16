package localmail

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var ErrAppleMailReaderNotImplemented = errors.New("apple mail reader scaffold not implemented")
var ErrAppleMailUnsupportedStore = errors.New("apple mail unsupported store")
var ErrAppleMailPermissionDenied = errors.New("apple mail permission denied")
var ErrAppleMailLockedOrBusy = errors.New("apple mail locked or busy")

const (
	AppleMailStatusSupported        = "supported"
	AppleMailStatusUnsupportedStore = "unsupported_store"
	AppleMailStatusPermissionDenied = "permission_denied"
	AppleMailStatusLockedOrBusy     = "locked_or_busy"

	appleMailBusyRetryAttempts = 3
	appleMailBusyTimeout       = 250 * time.Millisecond
)

var (
	appleMailBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	appleMailPairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	appleMailHeaderLinePattern  = regexp.MustCompile(`(?im)^(message-id|references|in-reply-to|authorization)\s*:\s*.*$`)
)

// AppleMailReader is the feature boundary for probing and scanning local Apple
// Mail stores. Implementations must access Apple Mail data read-only and return
// recoverable source-level errors for unsupported, inaccessible, or busy stores.
type AppleMailReader struct{}

// ProbeCompatibility reports whether the supplied Apple Mail store layout is
// supported and eligible for scanning. It must not extract messages or advance
// any cursor.
func (AppleMailReader) ProbeCompatibility(ctx context.Context, store AppleMailStore) (AppleMailCompatibilityReport, error) {
	if err := ctx.Err(); err != nil {
		return AppleMailCompatibilityReport{}, err
	}
	if store.PermissionDenied {
		report := AppleMailCompatibilityReport{
			Supported:       false,
			EligibleForScan: false,
			Status:          AppleMailStatusPermissionDenied,
			Diagnostics:     sanitizeAppleMailDiagnostics(store.DiagnosticInputs),
		}
		return report, AppleMailSourceError{Kind: AppleMailStatusPermissionDenied, Err: ErrAppleMailPermissionDenied}
	}
	if !isSupportedAppleMailLayout(store.Layout) {
		return AppleMailCompatibilityReport{
			Supported:       false,
			EligibleForScan: false,
			Status:          AppleMailStatusUnsupportedStore,
			Diagnostics:     sanitizeAppleMailDiagnostics(store.DiagnosticInputs),
		}, nil
	}
	return AppleMailCompatibilityReport{
		Supported:       true,
		EligibleForScan: true,
		Status:          AppleMailStatusSupported,
		Diagnostics:     sanitizeAppleMailDiagnostics(store.DiagnosticInputs),
	}, nil
}

// Scan extracts one deterministic bounded Apple Mail scan result for the
// requested store, mailbox, cursor, and lookback settings. Cursor advancement is
// outside this boundary; Scan only proposes progress.
func (AppleMailReader) Scan(ctx context.Context, request AppleMailScanRequest) (AppleMailScanResult, error) {
	if err := ctx.Err(); err != nil {
		return AppleMailScanResult{}, err
	}
	result := AppleMailScanResult{
		Diagnostics: sanitizeAppleMailDiagnostics(request.Store.DiagnosticInputs),
		Metadata: AppleMailScanMetadata{
			Unsupported:      request.Store.UnsupportedCount,
			PermissionErrors: request.Store.PermissionErrors,
			SchemaErrors:     request.Store.SchemaErrors,
		},
	}
	if request.Store.PermissionDenied {
		result.Recoverable = true
		result.ErrorKind = AppleMailStatusPermissionDenied
		return result, AppleMailSourceError{Kind: AppleMailStatusPermissionDenied, Err: ErrAppleMailPermissionDenied}
	}
	if !isSupportedAppleMailLayout(request.Store.Layout) {
		result.Recoverable = true
		result.ErrorKind = AppleMailStatusUnsupportedStore
		result.Metadata.Unsupported++
		return result, AppleMailSourceError{Kind: AppleMailStatusUnsupportedStore, Err: ErrAppleMailUnsupportedStore}
	}
	if request.Store.LockedOrBusy {
		result.Recoverable = true
		result.ErrorKind = AppleMailStatusLockedOrBusy
		result.RetryAttempts = appleMailBusyRetryAttempts
		result.BusyTimeout = appleMailBusyTimeout
		return result, AppleMailSourceError{Kind: AppleMailStatusLockedOrBusy, Err: ErrAppleMailLockedOrBusy}
	}
	return result, ErrAppleMailReaderNotImplemented
}

// OpenTrace reports the access mode the reader would use for SQLite and message
// files. It exists so acceptance tests can pin the read-only local data contract.
func (AppleMailReader) OpenTrace(ctx context.Context, store AppleMailStore) (AppleMailAccessTrace, error) {
	if err := ctx.Err(); err != nil {
		return AppleMailAccessTrace{}, err
	}
	if store.PermissionDenied {
		return AppleMailAccessTrace{}, AppleMailSourceError{Kind: AppleMailStatusPermissionDenied, Err: ErrAppleMailPermissionDenied}
	}
	if !isSupportedAppleMailLayout(store.Layout) {
		return AppleMailAccessTrace{}, AppleMailSourceError{Kind: AppleMailStatusUnsupportedStore, Err: ErrAppleMailUnsupportedStore}
	}
	return AppleMailAccessTrace{
		SQLiteReadOnly:       true,
		MessageFilesReadOnly: true,
		WriteOperations:      nil,
	}, nil
}

// AppleMailSourceError marks source-level Apple Mail failures that are safe to
// surface as recoverable sync failures without advancing any cursor.
type AppleMailSourceError struct {
	Kind string
	Err  error
}

func (err AppleMailSourceError) Error() string {
	if err.Err == nil {
		return err.Kind
	}
	if err.Kind == "" {
		return err.Err.Error()
	}
	return fmt.Sprintf("%s: %v", err.Kind, err.Err)
}

func (err AppleMailSourceError) Unwrap() error {
	return err.Err
}

func (err AppleMailSourceError) Recoverable() bool {
	return true
}

func isSupportedAppleMailLayout(layout string) bool {
	switch strings.ToLower(strings.TrimSpace(layout)) {
	case "macos14-sonoma", "macos15-sequoia":
		return true
	default:
		return false
	}
}

func sanitizeAppleMailDiagnostics(inputs []string) []string {
	if len(inputs) == 0 {
		return nil
	}
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		sanitized := sanitizeAppleMailDiagnostic(input)
		if sanitized != "" {
			out = append(out, sanitized)
		}
	}
	return out
}

func sanitizeAppleMailDiagnostic(input string) string {
	sanitized := appleMailHeaderLinePattern.ReplaceAllString(input, "[redacted-header]")
	sanitized = appleMailBearerTokenPattern.ReplaceAllString(sanitized, "[redacted-token]")
	sanitized = appleMailPairingCodePattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	if looksLikeBodyDiagnostic(sanitized) {
		return "[redacted-mail-content]"
	}
	return strings.TrimSpace(sanitized)
}

func looksLikeBodyDiagnostic(input string) bool {
	lowered := strings.ToLower(input)
	bodySignals := []string{"body", "secret", "customer"}
	for _, signal := range bodySignals {
		if strings.Contains(lowered, signal) {
			return true
		}
	}
	return false
}

// AppleMailStore describes a fixture-backed or production Apple Mail store for
// the reader boundary. Production implementations may populate only filesystem
// fields, while acceptance fixtures populate the record slices directly.
type AppleMailStore struct {
	Layout                  string
	Now                     time.Time
	PermissionDenied        bool
	LockedOrBusy            bool
	Mailboxes               []AppleMailMailbox
	Messages                []AppleMailRecord
	MessagesAddedDuringScan []AppleMailRecord
	UnsupportedCount        int
	PermissionErrors        int
	SchemaErrors            int
	DiagnosticInputs        []string
}

// AppleMailMailbox describes one source mailbox stream and its provider role.
type AppleMailMailbox struct {
	ID   string
	Role string
}

// AppleMailRecord is the normalized pre-ingestion record read from Apple Mail
// before it is converted to Message.
type AppleMailRecord struct {
	RowID                int64
	SourceAccount        string
	SourceMailbox        string
	SourceMessageID      string
	SourceThreadID       string
	OccurredAt           time.Time
	Subject              string
	From                 Address
	To                   []Address
	CC                   []Address
	BCC                  []Address
	BodyText             string
	BodyHTML             string
	RawHeaders           map[string]string
	HasAttachmentBinary  bool
	AttachmentParseError error
	CorruptBody          bool
	MalformedHeaders     bool
}

// AppleMailCompatibilityReport is the observable compatibility status for a
// candidate Apple Mail store.
type AppleMailCompatibilityReport struct {
	Supported       bool
	EligibleForScan bool
	Status          string
	Diagnostics     []string
}

// AppleMailScanRequest scopes one reader scan. BatchSize must be capped by the
// implementation at the ingestion API limit of 100 messages.
type AppleMailScanRequest struct {
	Store               AppleMailStore
	Cursor              *AppleMailCursor
	MailboxID           string
	InitialLookbackDays int
	BatchSize           int
	AccountIdentities   []string
}

// AppleMailScanResult contains emitted messages, deterministic chunks, a
// proposed cursor, recoverable failure details, and privacy-safe diagnostics.
type AppleMailScanResult struct {
	Messages                    []Message
	Chunks                      [][]Message
	CursorProposal              AppleMailCursor
	WatermarkAdvanced           bool
	Recoverable                 bool
	ErrorKind                   string
	AttachmentDiagnostics       []string
	Diagnostics                 []string
	InitializedFromBoundary     time.Time
	UpperBoundRowID             int64
	RetryAttempts               int
	BusyTimeout                 time.Duration
	ScannedMailboxIDs           []string
	PeakBufferedMessages        int
	LoadedFullMailboxBeforeEmit bool
	Metadata                    AppleMailScanMetadata
}

// AppleMailScanMetadata records aggregate scan counts. Diagnostic text must be
// stored separately and sanitized before it reaches user-visible surfaces.
type AppleMailScanMetadata struct {
	Scanned          int
	Emitted          int
	Skipped          int
	Unsupported      int
	PermissionErrors int
	SchemaErrors     int
	BodyWarnings     int
	HeaderWarnings   int
}

// AppleMailCursor is the per-mailbox progress cursor for Apple Mail streams.
type AppleMailCursor struct {
	MailboxID             string
	HighestRowID          int64
	LastSourceTimestamp   time.Time
	TieBreakerMessageID   string
	IncludesCompoundParts bool
}

// AppleMailAccessTrace exposes whether the reader attempted read-only access
// and whether any write operations were requested.
type AppleMailAccessTrace struct {
	SQLiteReadOnly       bool
	MessageFilesReadOnly bool
	WriteOperations      []string
}
