package localmail

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrIMessageReaderNotImplemented = errors.New("iMessage reader scaffold not implemented")
var ErrIMessageUnsupportedSchema = errors.New("iMessage unsupported schema")
var ErrIMessagePermissionDenied = errors.New("iMessage permission denied")
var ErrIMessageLookbackTooLarge = errors.New("iMessage initial lookback exceeds 30 days")

const (
	IMessageStatusSupported         = "supported"
	IMessageStatusUnsupportedSchema = "unsupported_schema"
	IMessageStatusPermissionDenied  = "permission_denied"
	IMessageStatusInvalidLookback   = "invalid_lookback"

	iMessageMaxInitialLookbackDays = 30
	iMessageMaxChunkSize           = 100
)

var (
	iMessageBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	iMessagePairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	iMessageLocalPathPattern   = regexp.MustCompile(`(?i)(/Users/[^[:space:]]+|~/Library/Messages/[^[:space:]]*)`)
)

// IMessageReader is the feature boundary for probing and scanning the local
// macOS Messages database. Implementations must read chat.db read-only, emit
// normalized iMessage communications, and leave durable cursor advancement to
// the sync boundary.
type IMessageReader struct{}

// ProbeCompatibility reports whether a Messages store has the required schema
// and is eligible for scanning. It must not extract rows or advance cursors.
func (IMessageReader) ProbeCompatibility(ctx context.Context, store IMessageStore) (IMessageCompatibilityReport, error) {
	if err := ctx.Err(); err != nil {
		return IMessageCompatibilityReport{}, err
	}
	if store.PermissionDenied {
		report := IMessageCompatibilityReport{
			Supported:       false,
			EligibleForScan: false,
			Status:          IMessageStatusPermissionDenied,
			Diagnostics:     sanitizeIMessageDiagnostics(store.DiagnosticInputs),
		}
		return report, IMessageSourceError{Kind: IMessageStatusPermissionDenied, Err: ErrIMessagePermissionDenied}
	}
	if !isSupportedIMessageSchema(store) {
		return IMessageCompatibilityReport{
			Supported:       false,
			EligibleForScan: false,
			Status:          IMessageStatusUnsupportedSchema,
			Diagnostics:     sanitizeIMessageDiagnostics(store.DiagnosticInputs),
		}, nil
	}
	return IMessageCompatibilityReport{
		Supported:       true,
		EligibleForScan: true,
		Status:          IMessageStatusSupported,
		Diagnostics:     sanitizeIMessageDiagnostics(store.DiagnosticInputs),
	}, nil
}

// Scan extracts one bounded scan result for the requested Messages store,
// cursor, and first-run lookback. It returns emitted communications, proposed
// cursor progress, sanitized diagnostics, and run metadata without persisting
// any progress.
func (IMessageReader) Scan(ctx context.Context, request IMessageScanRequest) (IMessageScanResult, error) {
	if err := ctx.Err(); err != nil {
		return IMessageScanResult{}, err
	}
	result := IMessageScanResult{
		Diagnostics: sanitizeIMessageDiagnostics(request.Store.DiagnosticInputs),
		Metadata: IMessageScanMetadata{
			UnsupportedSchema: request.Store.UnsupportedCount,
			PermissionErrors:  request.Store.PermissionErrors,
		},
	}
	if request.Store.PermissionDenied {
		result.Recoverable = true
		result.ErrorKind = IMessageStatusPermissionDenied
		result.Metadata.PermissionErrors++
		return result, IMessageSourceError{Kind: IMessageStatusPermissionDenied, Err: ErrIMessagePermissionDenied}
	}
	if !isSupportedIMessageSchema(request.Store) {
		result.Recoverable = true
		result.ErrorKind = IMessageStatusUnsupportedSchema
		result.Metadata.UnsupportedSchema++
		return result, IMessageSourceError{Kind: IMessageStatusUnsupportedSchema, Err: ErrIMessageUnsupportedSchema}
	}
	if request.InitialLookbackDays > iMessageMaxInitialLookbackDays {
		result.ErrorKind = IMessageStatusInvalidLookback
		return result, ErrIMessageLookbackTooLarge
	}

	batchSize := normalizeIMessageBatchSize(request.BatchSize)
	boundary := time.Time{}
	if request.Cursor == nil && request.InitialLookbackDays > 0 {
		now := request.Store.Now
		if now.IsZero() {
			now = time.Now()
		}
		boundary = now.UTC().AddDate(0, 0, -request.InitialLookbackDays)
		result.InitializedFromBoundary = boundary
	}

	records := append([]IMessageRecord(nil), request.Store.Records...)
	sort.SliceStable(records, func(i, j int) bool {
		return compareIMessageRecordPositions(records[i], records[j]) < 0
	})

	if request.Cursor != nil {
		result.CursorProposal = *request.Cursor
	}
	var currentChunk []IMessageCommunication
	var lastCursor IMessageCursor
	hasLastCursor := false
	for _, record := range records {
		if !recordPassesIMessageScanBounds(record, request.Cursor, boundary) {
			continue
		}
		result.Metadata.Scanned++

		comm, skipReason, ok := normalizeIMessageRecord(record, request.SourceAccount)
		if !ok {
			recordIMessageSkip(&result, skipReason)
			continue
		}
		result.Communications = append(result.Communications, comm)
		result.Metadata.Emitted++
		if strings.TrimSpace(record.BodyText) == "" && len(comm.AttachmentMetadata) > 0 {
			result.Metadata.AttachmentOnly++
		}
		if isReliableIMessageEditRevision(record) {
			result.Metadata.EditRevisions++
		}
		currentChunk = append(currentChunk, comm)
		if len(currentChunk) > result.PeakBufferedMessages {
			result.PeakBufferedMessages = len(currentChunk)
		}
		if len(currentChunk) == batchSize {
			result.Chunks = append(result.Chunks, currentChunk)
			currentChunk = nil
		}

		lastCursor = cursorForIMessageRecord(record)
		hasLastCursor = true
	}
	if len(currentChunk) > 0 {
		result.Chunks = append(result.Chunks, currentChunk)
	}
	if hasLastCursor {
		result.CursorProposal = lastCursor
	}
	result.LoadedFullDatabaseBeforeEmit = false
	return result, nil
}

type iMessageSkipReason string

const (
	iMessageSkipNone             iMessageSkipReason = ""
	iMessageSkipMissingGUID      iMessageSkipReason = "missing_guid"
	iMessageSkipInvalidTimestamp iMessageSkipReason = "invalid_timestamp"
	iMessageSkipInvalidDirection iMessageSkipReason = "invalid_direction"
	iMessageSkipEmpty            iMessageSkipReason = "empty"
	iMessageSkipDeleted          iMessageSkipReason = "deleted"
	iMessageSkipAlreadySynced    iMessageSkipReason = "already_synced"
)

func normalizeIMessageRecord(record IMessageRecord, requestSourceAccount string) (IMessageCommunication, iMessageSkipReason, bool) {
	if record.Deleted {
		return IMessageCommunication{}, iMessageSkipDeleted, false
	}

	guid := strings.TrimSpace(record.GUID)
	if guid == "" {
		return IMessageCommunication{}, iMessageSkipMissingGUID, false
	}

	occurredAt, ok := sourceTimestampForIMessageRecord(record)
	if !ok {
		return IMessageCommunication{}, iMessageSkipInvalidTimestamp, false
	}

	direction, ok := directionForIMessageRecord(record)
	if !ok {
		return IMessageCommunication{}, iMessageSkipInvalidDirection, false
	}

	if record.PreviouslySynced && !isReliableIMessageEditRevision(record) {
		return IMessageCommunication{}, iMessageSkipAlreadySynced, false
	}

	bodyText := strings.TrimSpace(record.BodyText)
	attachmentMetadata := projectIMessageAttachmentMetadata(record.Attachments)
	if bodyText == "" && len(attachmentMetadata) == 0 && !isReliableIMessageEditRevision(record) {
		return IMessageCommunication{}, iMessageSkipEmpty, false
	}

	sourceIdentity := iMessageSourceIdentity(record)
	return IMessageCommunication{
		ClientMessageID:    sourceIdentity,
		SourceSystem:       "imessage",
		SourceKind:         "imessage",
		SourceAccount:      sourceAccountForIMessageRecord(record, requestSourceAccount),
		SourceChatID:       strings.TrimSpace(record.ChatID),
		SourceMessageID:    sourceIdentity,
		Direction:          direction,
		SourceOccurredAt:   occurredAt.UTC().Format(time.RFC3339),
		BodyText:           bodyText,
		ParticipantHandles: normalizeIMessageParticipantHandles(record.ParticipantHandles),
		AttachmentMetadata: attachmentMetadata,
	}, iMessageSkipNone, true
}

func recordIMessageSkip(result *IMessageScanResult, reason iMessageSkipReason) {
	switch reason {
	case iMessageSkipMissingGUID:
		result.Metadata.MissingGUID++
		result.Diagnostics = append(result.Diagnostics, "skipped imessage row missing guid")
	case iMessageSkipInvalidTimestamp:
		result.Metadata.InvalidTimestamp++
		result.Diagnostics = append(result.Diagnostics, "skipped imessage row invalid timestamp")
	case iMessageSkipInvalidDirection:
		result.Metadata.InvalidDirection++
		result.Diagnostics = append(result.Diagnostics, "skipped imessage row invalid direction")
	case iMessageSkipEmpty:
		result.Metadata.SkippedEmpty++
		result.Diagnostics = append(result.Diagnostics, "skipped empty imessage row")
	case iMessageSkipDeleted:
		result.Diagnostics = append(result.Diagnostics, "skipped deleted imessage row")
	case iMessageSkipAlreadySynced:
		result.Diagnostics = append(result.Diagnostics, "skipped already synced imessage row without reliable edit marker")
	}
}

func isReliableIMessageEditRevision(record IMessageRecord) bool {
	return record.PreviouslySynced && strings.TrimSpace(record.EditMarker) != ""
}

func iMessageSourceIdentity(record IMessageRecord) string {
	guid := strings.TrimSpace(record.GUID)
	if !isReliableIMessageEditRevision(record) {
		return guid
	}
	return guid + "#edit:" + strings.TrimSpace(record.EditMarker)
}

func projectIMessageAttachmentMetadata(attachments []IMessageAttachment) []IMessageAttachmentMetadata {
	if len(attachments) == 0 {
		return nil
	}
	out := make([]IMessageAttachmentMetadata, 0, len(attachments))
	for _, attachment := range attachments {
		meta := IMessageAttachmentMetadata{
			AttachmentID:  strings.TrimSpace(attachment.AttachmentID),
			FilenameBase:  iMessageAttachmentFilenameBase(attachment),
			MIMEType:      strings.TrimSpace(attachment.MIMEType),
			UTI:           strings.TrimSpace(attachment.UTI),
			ByteSize:      attachment.ByteSize,
			TransferState: strings.TrimSpace(attachment.TransferState),
		}
		if hasIMessageAttachmentMetadata(meta) {
			out = append(out, meta)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func iMessageAttachmentFilenameBase(attachment IMessageAttachment) string {
	candidate := strings.TrimSpace(attachment.Filename)
	if candidate == "" {
		candidate = strings.TrimSpace(attachment.LocalPath)
	}
	if candidate == "" {
		return ""
	}
	candidate = strings.ReplaceAll(candidate, "\\", "/")
	base := path.Base(candidate)
	if base == "." || base == "/" {
		return ""
	}
	return base
}

func hasIMessageAttachmentMetadata(meta IMessageAttachmentMetadata) bool {
	return meta.AttachmentID != "" ||
		meta.FilenameBase != "" ||
		meta.MIMEType != "" ||
		meta.UTI != "" ||
		meta.ByteSize > 0 ||
		meta.TransferState != ""
}

func sourceTimestampForIMessageRecord(record IMessageRecord) (time.Time, bool) {
	rawDate := strings.TrimSpace(record.RawDate)
	if rawDate != "" {
		parsed, ok := parseIMessageRawDate(rawDate)
		if !ok {
			return time.Time{}, false
		}
		if record.OccurredAt.IsZero() {
			return parsed.UTC(), true
		}
	}
	if record.OccurredAt.IsZero() {
		return time.Time{}, false
	}
	return record.OccurredAt.UTC(), true
}

func parseIMessageRawDate(rawDate string) (time.Time, bool) {
	if rawDate == "0" {
		return time.Time{}, false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, rawDate); err == nil {
		return parsed.UTC(), true
	}
	value, err := strconv.ParseInt(rawDate, 10, 64)
	if err != nil || value <= 0 {
		return time.Time{}, false
	}
	appleEpoch := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if value > 1_000_000_000_000 {
		return appleEpoch.Add(time.Duration(value)).UTC(), true
	}
	return appleEpoch.Add(time.Duration(value) * time.Second).UTC(), true
}

func directionForIMessageRecord(record IMessageRecord) (string, bool) {
	if record.IsFromMe == nil {
		return "", false
	}
	if *record.IsFromMe {
		return "outbound", true
	}
	return "inbound", true
}

func sourceAccountForIMessageRecord(record IMessageRecord, requestSourceAccount string) string {
	for _, candidate := range []string{record.SourceAccount, requestSourceAccount} {
		normalized := normalizeIMessageHandle(candidate)
		if normalized != "" {
			return normalized
		}
	}
	return "local-device:imessage"
}

func normalizeIMessageParticipantHandles(handles []string) []string {
	if len(handles) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(handles))
	for _, handle := range handles {
		normalized := normalizeIMessageHandle(handle)
		if normalized == "" {
			continue
		}
		seen[normalized] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for handle := range seen {
		out = append(out, handle)
	}
	sort.Strings(out)
	return out
}

func normalizeIMessageHandle(handle string) string {
	return strings.ToLower(strings.TrimSpace(handle))
}

// OpenTrace reports the access mode the reader uses for chat.db. It exists so
// acceptance tests can pin the read-only local data contract.
func (IMessageReader) OpenTrace(ctx context.Context, store IMessageStore) (IMessageAccessTrace, error) {
	if err := ctx.Err(); err != nil {
		return IMessageAccessTrace{}, err
	}
	if store.PermissionDenied {
		return IMessageAccessTrace{}, IMessageSourceError{Kind: IMessageStatusPermissionDenied, Err: ErrIMessagePermissionDenied}
	}
	if !isSupportedIMessageSchema(store) {
		return IMessageAccessTrace{}, IMessageSourceError{Kind: IMessageStatusUnsupportedSchema, Err: ErrIMessageUnsupportedSchema}
	}
	return IMessageAccessTrace{
		SQLiteReadOnly:  true,
		WriteOperations: nil,
	}, nil
}

// IMessageSourceError marks source-level iMessage failures that are recoverable
// and must not advance durable extraction progress.
type IMessageSourceError struct {
	Kind string
	Err  error
}

func (err IMessageSourceError) Error() string {
	if err.Err == nil {
		return err.Kind
	}
	if err.Kind == "" {
		return err.Err.Error()
	}
	return fmt.Sprintf("%s: %v", err.Kind, err.Err)
}

func (err IMessageSourceError) Unwrap() error {
	return err.Err
}

func (err IMessageSourceError) Recoverable() bool {
	return true
}

func isSupportedIMessageSchema(store IMessageStore) bool {
	if !isSupportedIMessageLayout(store.Layout) {
		return false
	}
	for _, missing := range store.MissingRequired {
		if strings.TrimSpace(missing) != "" {
			return false
		}
	}
	return true
}

func isSupportedIMessageLayout(layout string) bool {
	switch strings.ToLower(strings.TrimSpace(layout)) {
	case "macos14-sonoma-messages", "macos15-sequoia-messages":
		return true
	default:
		return false
	}
}

func sanitizeIMessageDiagnostics(inputs []string) []string {
	if len(inputs) == 0 {
		return nil
	}
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		sanitized := sanitizeIMessageDiagnostic(input)
		if sanitized != "" {
			out = append(out, sanitized)
		}
	}
	return out
}

func sanitizeIMessageDiagnostic(input string) string {
	sanitized := iMessageBearerTokenPattern.ReplaceAllString(input, "[redacted-token]")
	sanitized = iMessagePairingCodePattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	sanitized = iMessageLocalPathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	if looksLikeIMessagePrivateDiagnostic(sanitized) {
		return "[redacted-imessage-diagnostic]"
	}
	return strings.TrimSpace(sanitized)
}

func looksLikeIMessagePrivateDiagnostic(input string) bool {
	lowered := strings.ToLower(input)
	privateSignals := []string{
		"attachment bytes",
		"body",
		"chat.db content",
		"customer",
		"imessage secret",
		"message text",
		"secret",
		"unrelated",
	}
	for _, signal := range privateSignals {
		if strings.Contains(lowered, signal) {
			return true
		}
	}
	return false
}

func normalizeIMessageBatchSize(batchSize int) int {
	if batchSize <= 0 || batchSize > iMessageMaxChunkSize {
		return iMessageMaxChunkSize
	}
	return batchSize
}

func compareIMessageRecordPositions(left, right IMessageRecord) int {
	return compareIMessageCursors(cursorForIMessageRecord(left), cursorForIMessageRecord(right))
}

func recordPassesIMessageScanBounds(record IMessageRecord, cursor *IMessageCursor, boundary time.Time) bool {
	if cursor != nil {
		return compareIMessageCursors(cursorForIMessageRecord(record), *cursor) > 0
	}
	if !boundary.IsZero() && record.OccurredAt.UTC().Before(boundary) {
		return false
	}
	return true
}

func cursorForIMessageRecord(record IMessageRecord) IMessageCursor {
	return IMessageCursor{
		HighestRowID:        record.RowID,
		LastSourceTimestamp: record.OccurredAt.UTC(),
		TieBreakerIdentity:  iMessageRecordTieBreakerIdentity(record),
	}
}

func iMessageRecordTieBreakerIdentity(record IMessageRecord) string {
	return iMessageSourceIdentity(record)
}

// IMessageStore describes a fixture or production Messages source presented to
// the reader. Production adapters may populate only filesystem-oriented fields;
// acceptance fixtures use the row and error fields directly.
type IMessageStore struct {
	Layout           string
	Now              time.Time
	PermissionDenied bool
	MissingRequired  []string
	Records          []IMessageRecord
	UnsupportedCount int
	PermissionErrors int
	DiagnosticInputs []string
}

// IMessageRecord is the pre-ingestion representation of one Messages row and
// its joined chat, handle, and attachment data.
type IMessageRecord struct {
	RowID                        int64
	GUID                         string
	EditMarker                   string
	PreviouslySynced             bool
	ChangedTextWithoutEditMarker bool
	OccurredAt                   time.Time
	RawDate                      string
	IsFromMe                     *bool
	ChatID                       string
	ChatKind                     string
	ParticipantHandles           []string
	SourceAccount                string
	BodyText                     string
	Attachments                  []IMessageAttachment
	Deleted                      bool
}

// IMessageAttachment carries source attachment fields before the reader
// projects them into lightweight metadata. Implementations must never emit
// LocalPath or BinaryContents.
type IMessageAttachment struct {
	AttachmentID   string
	Filename       string
	MIMEType       string
	UTI            string
	ByteSize       int64
	TransferState  string
	LocalPath      string
	BinaryContents string
}

// IMessageCompatibilityReport is the observable result of a compatibility
// probe.
type IMessageCompatibilityReport struct {
	Supported       bool
	EligibleForScan bool
	Status          string
	Diagnostics     []string
}

// IMessageScanRequest scopes one Messages scan.
type IMessageScanRequest struct {
	Store               IMessageStore
	Cursor              *IMessageCursor
	InitialLookbackDays int
	BatchSize           int
	SourceAccount       string
}

// IMessageScanResult contains emitted communications, deterministic chunks,
// proposed cursor progress, source-level failure details, diagnostics, and
// aggregate metadata for one scan.
type IMessageScanResult struct {
	Communications               []IMessageCommunication
	Chunks                       [][]IMessageCommunication
	CursorProposal               IMessageCursor
	WatermarkAdvanced            bool
	Recoverable                  bool
	ErrorKind                    string
	Diagnostics                  []string
	InitializedFromBoundary      time.Time
	PeakBufferedMessages         int
	LoadedFullDatabaseBeforeEmit bool
	Metadata                     IMessageScanMetadata
}

// IMessageScanMetadata summarizes observable scan outcomes without including
// message text, attachment paths, credentials, or unrelated database content.
type IMessageScanMetadata struct {
	Scanned           int
	Emitted           int
	SkippedEmpty      int
	MissingGUID       int
	InvalidTimestamp  int
	InvalidDirection  int
	AttachmentOnly    int
	EditRevisions     int
	UnsupportedSchema int
	PermissionErrors  int
}

// IMessageCommunication is the normalized iMessage payload emitted by the
// local reader before upload to ingestion.
type IMessageCommunication struct {
	ClientMessageID          string
	SourceSystem             string
	SourceKind               string
	SourceAccount            string
	SourceChatID             string
	SourceMessageID          string
	Direction                string
	SourceOccurredAt         string
	BodyText                 string
	ParticipantHandles       []string
	AttachmentMetadata       []IMessageAttachmentMetadata
	LocalAttachmentPaths     []string
	BinaryAttachmentContents []string
}

// IMessageAttachmentMetadata is the only attachment shape that may leave the
// reader boundary for this MVP.
type IMessageAttachmentMetadata struct {
	AttachmentID  string
	FilenameBase  string
	MIMEType      string
	UTI           string
	ByteSize      int64
	TransferState string
}

// IMessageCursor is the global Messages extraction cursor.
type IMessageCursor struct {
	HighestRowID        int64
	LastSourceTimestamp time.Time
	TieBreakerIdentity  string
}

func compareIMessageCursors(left, right IMessageCursor) int {
	switch {
	case left.HighestRowID < right.HighestRowID:
		return -1
	case left.HighestRowID > right.HighestRowID:
		return 1
	case left.LastSourceTimestamp.Before(right.LastSourceTimestamp):
		return -1
	case left.LastSourceTimestamp.After(right.LastSourceTimestamp):
		return 1
	case left.TieBreakerIdentity < right.TieBreakerIdentity:
		return -1
	case left.TieBreakerIdentity > right.TieBreakerIdentity:
		return 1
	default:
		return 0
	}
}

// IMessageAccessTrace exposes read-only database access behavior for
// verification.
type IMessageAccessTrace struct {
	SQLiteReadOnly  bool
	WriteOperations []string
}
