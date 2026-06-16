package localmail

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"
)

var ErrAppleMailReaderNotImplemented = errors.New("apple mail reader scaffold not implemented")
var ErrAppleMailUnsupportedStore = errors.New("apple mail unsupported store")
var ErrAppleMailPermissionDenied = errors.New("apple mail permission denied")
var ErrAppleMailLockedOrBusy = errors.New("apple mail locked or busy")
var ErrAppleMailLookbackTooLarge = errors.New("apple mail initial lookback exceeds 30 days")

const (
	AppleMailStatusSupported        = "supported"
	AppleMailStatusUnsupportedStore = "unsupported_store"
	AppleMailStatusPermissionDenied = "permission_denied"
	AppleMailStatusLockedOrBusy     = "locked_or_busy"
	AppleMailStatusInvalidLookback  = "invalid_lookback"

	appleMailBusyRetryAttempts = 3
	appleMailBusyTimeout       = 250 * time.Millisecond
	appleMailMaxBatchSize      = 100
	appleMailMaxLookbackDays   = 30
)

var (
	appleMailBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	appleMailPairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	appleMailHeaderLinePattern  = regexp.MustCompile(`(?im)^(message-id|references|in-reply-to|authorization)\s*:\s*.*$`)
	appleMailMessageIDPattern   = regexp.MustCompile(`^<[^<>\s@]+@[^<>\s@]+>$`)
	appleMailReferencesPattern  = regexp.MustCompile(`^<[^<>\s@]+@[^<>\s@]+>(\s+<[^<>\s@]+@[^<>\s@]+>)*$`)
	appleMailScriptStylePattern = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	appleMailTagPattern         = regexp.MustCompile(`(?s)<[^>]+>`)
	appleMailWhitespacePattern  = regexp.MustCompile(`\s+`)
)

const appleMailMaxBodyHTMLBytes = 1 << 20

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
	if request.InitialLookbackDays > appleMailMaxLookbackDays {
		result.Recoverable = true
		result.ErrorKind = AppleMailStatusInvalidLookback
		return result, AppleMailSourceError{Kind: AppleMailStatusInvalidLookback, Err: ErrAppleMailLookbackTooLarge}
	}

	batchSize := boundedAppleMailBatchSize(request.BatchSize)
	scanBoundary := appleMailLookbackBoundary(request)
	if !scanBoundary.IsZero() {
		result.InitializedFromBoundary = scanBoundary
		result.CursorProposal.LastSourceTimestamp = scanBoundary
		result.CursorProposal.IncludesCompoundParts = true
	}
	result.UpperBoundRowID = appleMailUpperBoundRowID(request.Store.Messages)
	allowedMailboxes := appleMailIncludedMailboxSet(request.Store.Mailboxes, request.Store.Messages, request.MailboxID)
	result.ScannedMailboxIDs = appleMailIncludedMailboxIDs(request.Store.Mailboxes, request.Store.Messages, request.MailboxID)
	mailboxRoles := appleMailMailboxRoleByID(request.Store.Mailboxes)
	normalizer := appleMailNormalizer{
		accountIdentities: appleMailAccountIdentitySet(request.AccountIdentities),
		mailboxRoles:      mailboxRoles,
	}

	records := append([]AppleMailRecord(nil), request.Store.Messages...)
	sort.SliceStable(records, func(i, j int) bool {
		return compareAppleMailRecords(records[i], records[j]) < 0
	})

	selectedRecordsBySource := make(map[string]AppleMailRecord)
	currentChunk := make([]Message, 0, batchSize)
	flushChunk := func() {
		if len(currentChunk) == 0 {
			return
		}
		chunk := append([]Message(nil), currentChunk...)
		result.Chunks = append(result.Chunks, chunk)
		currentChunk = currentChunk[:0]
	}

	for _, record := range records {
		if !appleMailRecordInMailboxSet(record, allowedMailboxes, request.MailboxID) {
			continue
		}
		if record.RowID > result.UpperBoundRowID {
			continue
		}
		if !scanBoundary.IsZero() && record.OccurredAt.Before(scanBoundary) {
			continue
		}
		if request.Cursor != nil && !appleMailRecordAfterCursor(record, *request.Cursor) {
			continue
		}

		result.Metadata.Scanned++
		if record.CorruptBody {
			result.Metadata.Skipped++
			result.Metadata.BodyWarnings++
			result.Diagnostics = append(result.Diagnostics, sanitizeAppleMailDiagnostic("apple_mail content parse warning"))
			result.CursorProposal = advanceAppleMailCursorProposal(result.CursorProposal, record)
			continue
		}

		key := appleMailRecordSourceIdentity(record)
		if selected, ok := selectedRecordsBySource[key]; !ok || appleMailPreferredDuplicateRecord(record, selected, mailboxRoles) {
			selectedRecordsBySource[key] = record
		}
	}

	selectedRecords := make([]AppleMailRecord, 0, len(selectedRecordsBySource))
	for _, record := range selectedRecordsBySource {
		selectedRecords = append(selectedRecords, record)
	}
	sort.SliceStable(selectedRecords, func(i, j int) bool {
		return compareAppleMailRecords(selectedRecords[i], selectedRecords[j]) < 0
	})

	for _, record := range selectedRecords {
		message, diagnostics, warnings := appleMailRecordToMessage(record, normalizer)
		result.Messages = append(result.Messages, message)
		currentChunk = append(currentChunk, message)
		if len(currentChunk) > result.PeakBufferedMessages {
			result.PeakBufferedMessages = len(currentChunk)
		}
		result.Metadata.Emitted++
		result.Metadata.BodyWarnings += warnings.body
		result.Metadata.HeaderWarnings += warnings.header
		result.AttachmentDiagnostics = append(result.AttachmentDiagnostics, warnings.attachmentDiagnostics...)
		result.Diagnostics = append(result.Diagnostics, diagnostics...)
		result.CursorProposal = advanceAppleMailCursorProposal(result.CursorProposal, record)
		if len(currentChunk) == batchSize {
			flushChunk()
		}
	}
	flushChunk()
	if result.CursorProposal.MailboxID == "" && request.Cursor != nil {
		result.CursorProposal = *request.Cursor
	}
	return result, nil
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

func boundedAppleMailBatchSize(requested int) int {
	if requested <= 0 || requested > appleMailMaxBatchSize {
		return appleMailMaxBatchSize
	}
	return requested
}

func appleMailLookbackBoundary(request AppleMailScanRequest) time.Time {
	if request.Cursor != nil || request.InitialLookbackDays <= 0 {
		return time.Time{}
	}
	now := request.Store.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return now.AddDate(0, 0, -request.InitialLookbackDays)
}

func appleMailUpperBoundRowID(records []AppleMailRecord) int64 {
	var upperBound int64
	for _, record := range records {
		if record.RowID > upperBound {
			upperBound = record.RowID
		}
	}
	return upperBound
}

func appleMailIncludedMailboxSet(mailboxes []AppleMailMailbox, records []AppleMailRecord, requested string) map[string]struct{} {
	ids := make(map[string]struct{})
	requested = strings.TrimSpace(requested)
	if requested != "" {
		ids[requested] = struct{}{}
		return ids
	}
	if len(mailboxes) > 0 {
		for _, mailbox := range mailboxes {
			id := strings.TrimSpace(mailbox.ID)
			if id == "" || appleMailMailboxExcluded(mailbox) {
				continue
			}
			ids[id] = struct{}{}
		}
		return ids
	}
	for _, record := range records {
		id := strings.TrimSpace(record.SourceMailbox)
		if id != "" {
			ids[id] = struct{}{}
		}
	}
	return ids
}

func appleMailIncludedMailboxIDs(mailboxes []AppleMailMailbox, records []AppleMailRecord, requested string) []string {
	set := appleMailIncludedMailboxSet(mailboxes, records, requested)
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func appleMailMailboxExcluded(mailbox AppleMailMailbox) bool {
	role := strings.ToLower(strings.TrimSpace(mailbox.Role))
	if role == "" {
		role = strings.ToLower(strings.TrimSpace(mailbox.ID))
	}
	switch role {
	case "trash", "junk", "spam", "draft", "drafts":
		return true
	default:
		return false
	}
}

func appleMailRecordInMailboxSet(record AppleMailRecord, allowed map[string]struct{}, requested string) bool {
	mailboxID := strings.TrimSpace(record.SourceMailbox)
	if strings.TrimSpace(requested) != "" {
		return mailboxID == strings.TrimSpace(requested)
	}
	if len(allowed) == 0 {
		return true
	}
	_, ok := allowed[mailboxID]
	return ok
}

func appleMailRecordAfterCursor(record AppleMailRecord, cursor AppleMailCursor) bool {
	if cursor.MailboxID != "" && record.SourceMailbox != cursor.MailboxID {
		return true
	}
	if record.RowID != cursor.HighestRowID {
		return record.RowID > cursor.HighestRowID
	}
	if !record.OccurredAt.Equal(cursor.LastSourceTimestamp) {
		return record.OccurredAt.After(cursor.LastSourceTimestamp)
	}
	return record.SourceMessageID > cursor.TieBreakerMessageID
}

func appleMailCursorForRecord(record AppleMailRecord) AppleMailCursor {
	return AppleMailCursor{
		MailboxID:             record.SourceMailbox,
		HighestRowID:          record.RowID,
		LastSourceTimestamp:   record.OccurredAt,
		TieBreakerMessageID:   record.SourceMessageID,
		IncludesCompoundParts: true,
	}
}

func advanceAppleMailCursorProposal(current AppleMailCursor, record AppleMailRecord) AppleMailCursor {
	if current.MailboxID == "" && current.HighestRowID == 0 && current.LastSourceTimestamp.IsZero() && current.TieBreakerMessageID == "" {
		return appleMailCursorForRecord(record)
	}
	if appleMailRecordAfterCursor(record, current) {
		return appleMailCursorForRecord(record)
	}
	return current
}

func compareAppleMailRecords(left, right AppleMailRecord) int {
	if left.SourceMailbox != right.SourceMailbox {
		if left.SourceMailbox < right.SourceMailbox {
			return -1
		}
		return 1
	}
	if left.RowID != right.RowID {
		if left.RowID < right.RowID {
			return -1
		}
		return 1
	}
	if !left.OccurredAt.Equal(right.OccurredAt) {
		if left.OccurredAt.Before(right.OccurredAt) {
			return -1
		}
		return 1
	}
	if left.SourceMessageID < right.SourceMessageID {
		return -1
	}
	if left.SourceMessageID > right.SourceMessageID {
		return 1
	}
	return 0
}

type appleMailNormalizer struct {
	accountIdentities map[string]struct{}
	mailboxRoles      map[string]string
}

type appleMailRecordWarnings struct {
	body                  int
	header                int
	attachmentDiagnostics []string
}

func appleMailRecordToMessage(record AppleMailRecord, normalizer appleMailNormalizer) (Message, []string, appleMailRecordWarnings) {
	sourceAccount := strings.TrimSpace(record.SourceAccount)
	sourceMailbox := strings.TrimSpace(record.SourceMailbox)
	sourceMessageID := appleMailSourceMessageID(record)
	sourceOccurredAt := ""
	var occurredAt *time.Time
	if !record.OccurredAt.IsZero() {
		normalized := record.OccurredAt.UTC()
		sourceOccurredAt = normalized.Format(time.RFC3339Nano)
		occurredAt = &normalized
	}
	direction, diagnostics := appleMailInferDirection(record, normalizer)
	bodyText, bodyHTML, bodyWarnings := appleMailNormalizeBody(record)
	rawHeaders, headerWarnings := appleMailThreadingHeaders(record)
	attachmentWarnings := appleMailAttachmentWarnings(record)
	if bodyWarnings > 0 {
		diagnostics = append(diagnostics, sanitizeAppleMailDiagnostic("apple_mail content parse warning"))
	}
	if headerWarnings > 0 {
		diagnostics = append(diagnostics, sanitizeAppleMailDiagnostic("apple_mail threading header parse warning"))
	}
	message := Message{
		ClientMessageID:    strings.Join([]string{"apple_mail", sourceAccount, sourceMessageID}, ":"),
		SourceSystem:       "apple_mail",
		SourceAccount:      sourceAccount,
		SourceMailbox:      sourceMailbox,
		SourceMessageID:    sourceMessageID,
		SourceThreadID:     record.SourceThreadID,
		SourceKind:         "email",
		Direction:          direction,
		Subject:            record.Subject,
		From:               record.From,
		To:                 append([]Address(nil), record.To...),
		CC:                 append([]Address(nil), record.CC...),
		BCC:                append([]Address(nil), record.BCC...),
		BodyText:           bodyText,
		BodyHTML:           bodyHTML,
		RawHeaders:         rawHeaders,
		SourceOccurredAt:   sourceOccurredAt,
		SourceTimestamp:    sourceOccurredAt,
		ParticipantHandles: appleMailParticipantHandles(record),
	}
	if occurredAt != nil {
		if direction == "outbound" {
			message.SentAt = occurredAt
		} else {
			message.ReceivedAt = occurredAt
		}
	}
	return message, diagnostics, appleMailRecordWarnings{
		body:                  bodyWarnings + attachmentWarnings.body,
		header:                headerWarnings,
		attachmentDiagnostics: attachmentWarnings.attachmentDiagnostics,
	}
}

func appleMailNormalizeBody(record AppleMailRecord) (string, string, int) {
	bodyText := strings.TrimSpace(record.BodyText)
	bodyHTML := strings.TrimSpace(record.BodyHTML)
	warnings := 0
	if len(bodyHTML) > appleMailMaxBodyHTMLBytes {
		bodyHTML = ""
		warnings++
	}
	if bodyText == "" && bodyHTML != "" {
		bodyText = appleMailHTMLToText(bodyHTML)
		if bodyText == "" {
			warnings++
		}
	}
	return bodyText, bodyHTML, warnings
}

func appleMailHTMLToText(input string) string {
	withoutScripts := appleMailScriptStylePattern.ReplaceAllString(input, " ")
	withoutTags := appleMailTagPattern.ReplaceAllString(withoutScripts, " ")
	unescaped := html.UnescapeString(withoutTags)
	return strings.TrimSpace(appleMailWhitespacePattern.ReplaceAllString(unescaped, " "))
}

func appleMailThreadingHeaders(record AppleMailRecord) (map[string]string, int) {
	out := map[string]string{}
	warned := record.MalformedHeaders
	for key, value := range record.RawHeaders {
		canonical, ok := appleMailCanonicalThreadingHeader(key)
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if !appleMailValidThreadingHeader(canonical, trimmed) {
			warned = true
			continue
		}
		out[canonical] = trimmed
	}
	if len(out) == 0 {
		out = nil
	}
	if warned {
		return out, 1
	}
	return out, 0
}

func appleMailCanonicalThreadingHeader(key string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "message-id":
		return "Message-ID", true
	case "in-reply-to":
		return "In-Reply-To", true
	case "references":
		return "References", true
	default:
		return "", false
	}
}

func appleMailValidThreadingHeader(key, value string) bool {
	if value == "" {
		return false
	}
	switch key {
	case "Message-ID", "In-Reply-To":
		return appleMailMessageIDPattern.MatchString(value)
	case "References":
		return appleMailReferencesPattern.MatchString(value)
	default:
		return false
	}
}

func appleMailAttachmentWarnings(record AppleMailRecord) appleMailRecordWarnings {
	if !record.HasAttachmentBinary && record.AttachmentParseError == nil {
		return appleMailRecordWarnings{}
	}
	warnings := appleMailRecordWarnings{}
	if record.AttachmentParseError != nil {
		warnings.body = 1
		warnings.attachmentDiagnostics = append(warnings.attachmentDiagnostics, sanitizeAppleMailAttachmentDiagnostic(record.AttachmentParseError))
	}
	return warnings
}

func sanitizeAppleMailAttachmentDiagnostic(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeAppleMailDiagnostic("apple_mail attachment parse warning")
}

func appleMailRecordSourceIdentity(record AppleMailRecord) string {
	return strings.Join([]string{strings.ToLower(strings.TrimSpace(record.SourceAccount)), appleMailSourceMessageID(record)}, "\x00")
}

func appleMailSourceMessageID(record AppleMailRecord) string {
	sourceMessageID := strings.TrimSpace(record.SourceMessageID)
	if sourceMessageID != "" {
		return sourceMessageID
	}
	if record.RowID != 0 {
		return fmt.Sprintf("row:%d", record.RowID)
	}
	return "unknown"
}

func appleMailAccountIdentitySet(identities []string) map[string]struct{} {
	set := make(map[string]struct{}, len(identities))
	for _, identity := range identities {
		if normalized := normalizeAppleMailEmail(identity); normalized != "" {
			set[normalized] = struct{}{}
		}
	}
	return set
}

func appleMailMailboxRoleByID(mailboxes []AppleMailMailbox) map[string]string {
	roles := make(map[string]string, len(mailboxes))
	for _, mailbox := range mailboxes {
		id := strings.TrimSpace(mailbox.ID)
		if id == "" {
			continue
		}
		roles[id] = normalizeAppleMailMailboxRole(mailbox.Role)
	}
	return roles
}

func appleMailInferDirection(record AppleMailRecord, normalizer appleMailNormalizer) (string, []string) {
	if from := normalizeAppleMailEmail(record.From.Email); from != "" {
		if sourceAccount := normalizeAppleMailEmail(record.SourceAccount); sourceAccount != "" && from == sourceAccount {
			return "outbound", nil
		}
		if _, ok := normalizer.accountIdentities[from]; ok {
			return "outbound", nil
		}
	}

	switch appleMailMailboxDirectionRole(record.SourceMailbox, normalizer.mailboxRoles) {
	case "outbound":
		return "outbound", nil
	case "inbound":
		return "inbound", nil
	default:
		return "inbound", []string{sanitizeAppleMailDiagnostic("apple_mail ambiguous direction defaulted to inbound")}
	}
}

func appleMailMailboxDirectionRole(mailboxID string, mailboxRoles map[string]string) string {
	role := normalizeAppleMailMailboxRole(mailboxRoles[strings.TrimSpace(mailboxID)])
	if role == "" {
		role = normalizeAppleMailMailboxRole(mailboxID)
	}
	switch role {
	case "sent", "sent messages", "sent-mail", "sent_mail", "outbox":
		return "outbound"
	case "inbox":
		return "inbound"
	default:
		return ""
	}
}

func appleMailPreferredDuplicateRecord(candidate, current AppleMailRecord, mailboxRoles map[string]string) bool {
	candidateRank := appleMailMailboxPreferenceRank(candidate.SourceMailbox, mailboxRoles)
	currentRank := appleMailMailboxPreferenceRank(current.SourceMailbox, mailboxRoles)
	if candidateRank != currentRank {
		return candidateRank < currentRank
	}
	return compareAppleMailRecords(candidate, current) < 0
}

func appleMailMailboxPreferenceRank(mailboxID string, mailboxRoles map[string]string) int {
	role := normalizeAppleMailMailboxRole(mailboxRoles[strings.TrimSpace(mailboxID)])
	if role == "" {
		role = normalizeAppleMailMailboxRole(mailboxID)
	}
	switch role {
	case "sent", "sent messages", "sent-mail", "sent_mail", "outbox":
		return 0
	case "inbox":
		return 1
	case "archive", "all", "all mail", "all-mail", "all_mail":
		return 2
	case "trash", "junk", "spam", "draft", "drafts":
		return 9
	default:
		return 3
	}
}

func appleMailParticipantHandles(record AppleMailRecord) []string {
	seen := map[string]struct{}{}
	add := func(address Address) {
		if email := normalizeAppleMailEmail(address.Email); email != "" {
			seen[email] = struct{}{}
		}
	}
	add(record.From)
	for _, address := range record.To {
		add(address)
	}
	for _, address := range record.CC {
		add(address)
	}
	for _, address := range record.BCC {
		add(address)
	}
	handles := make([]string, 0, len(seen))
	for email := range seen {
		handles = append(handles, email)
	}
	sort.Strings(handles)
	return handles
}

func normalizeAppleMailEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func normalizeAppleMailMailboxRole(role string) string {
	return strings.ToLower(strings.TrimSpace(role))
}

func cloneAppleMailHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]string, len(headers))
	for key, value := range headers {
		out[key] = value
	}
	return out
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
