package sync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

var ErrAppleMailSyncNotImplemented = errors.New("apple mail sync scaffold not implemented")
var ErrAppleMailSyncUnsafeOutcome = errors.New("apple mail sync unsafe cloud outcome")
var ErrAppleMailSyncSourceFailure = errors.New("apple mail sync source failure")
var ErrAppleMailSyncMissingWatermarkStore = errors.New("apple mail sync watermark store is required")

var (
	appleMailSyncBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	appleMailSyncPairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	appleMailSyncHeaderPattern      = regexp.MustCompile(`(?i)(message-id|references|in-reply-to|authorization)\s*:\s*[^\r\n]+`)
)

// AppleMailSyncChunkRequest describes one cloud-upload outcome and proposed
// Apple Mail cursor advancement. Implementations must advance the watermark
// only when the request and item results make the proposed cursor safe.
type AppleMailSyncChunkRequest struct {
	Store          watermark.Store
	SourceAccount  string
	SourceStreamID string
	Messages       []localmail.Message
	PreviousCursor localmail.AppleMailCursor
	ProposedCursor localmail.AppleMailCursor
	Cloud          AppleMailCloudOutcome
	Quarantines    []watermark.QuarantineRecord
	ScanErr        error
}

// AppleMailCloudOutcome is the observable ingestion result for one attempted
// Apple Mail chunk upload.
type AppleMailCloudOutcome struct {
	ItemResults []AppleMailItemResult
	RequestErr  error
}

// AppleMailItemResult maps one uploaded source message to a cloud result.
type AppleMailItemResult struct {
	SourceMessageID string
	Result          string
}

// AppleMailSyncChunkResult reports whether durable Apple Mail progress moved.
type AppleMailSyncChunkResult struct {
	WatermarkAdvanced bool
	Cursor            localmail.AppleMailCursor
}

// RunAppleMailSyncChunk applies cloud item outcomes to the Apple Mail cursor
// boundary. It must reject unsafe advancement on request failures or unsafe
// item failures.
func RunAppleMailSyncChunk(ctx context.Context, request AppleMailSyncChunkRequest) (AppleMailSyncChunkResult, error) {
	if err := ctx.Err(); err != nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	if request.Store == nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, ErrAppleMailSyncMissingWatermarkStore
	}

	stream, err := appleMailSourceStreamForRequest(request)
	if err != nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	previousEnvelope, err := appleMailCursorEnvelope(request.PreviousCursor)
	if err != nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	proposedEnvelope, err := appleMailCursorEnvelope(request.ProposedCursor)
	if err != nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, err
	}

	if request.ScanErr != nil {
		return AppleMailSyncChunkResult{Cursor: request.PreviousCursor},
			fmt.Errorf("%w: %s", ErrAppleMailSyncSourceFailure, sanitizeAppleMailSyncDiagnostic(request.ScanErr.Error()))
	}

	itemResults, unsafeErr := appleMailWatermarkItemResults(request.Messages, request.Cloud.ItemResults)
	attempt := watermark.BatchAdvance{
		Stream:         stream,
		ExpectedCursor: previousEnvelope,
		ProposedCursor: proposedEnvelope,
		ItemResults:    itemResults,
		Quarantines:    request.Quarantines,
		RequestErr:     request.Cloud.RequestErr,
	}
	advance, err := request.Store.AdvanceAfterBatch(ctx, attempt)
	if err != nil {
		cursor := request.PreviousCursor
		if advance.Cursor.Version != 0 {
			if decoded, decodeErr := appleMailCursorFromEnvelope(advance.Cursor); decodeErr == nil {
				cursor = decoded
			}
		}
		return AppleMailSyncChunkResult{Cursor: cursor}, err
	}
	cursor := request.PreviousCursor
	if advance.Cursor.Version != 0 {
		decoded, err := appleMailCursorFromEnvelope(advance.Cursor)
		if err != nil {
			return AppleMailSyncChunkResult{Cursor: request.PreviousCursor}, err
		}
		cursor = decoded
	}
	result := AppleMailSyncChunkResult{
		WatermarkAdvanced: advance.Advanced,
		Cursor:            cursor,
	}
	if request.Cloud.RequestErr != nil {
		return result, fmt.Errorf("%w: %s", ErrAppleMailSyncUnsafeOutcome, sanitizeAppleMailSyncDiagnostic(request.Cloud.RequestErr.Error()))
	}
	if unsafeErr != nil {
		return result, unsafeErr
	}
	return result, nil
}

// AppleMailSourceStream maps an Apple Mail account/mailbox pair to the durable
// watermark stream key used by the local watermark store.
func AppleMailSourceStream(sourceAccount, mailboxID string) watermark.SourceStream {
	return watermark.SourceStream{
		SourceSystem:   "apple_mail",
		SourceAccount:  strings.TrimSpace(sourceAccount),
		SourceStreamID: appleMailSourceStreamID(mailboxID),
	}
}

// AppleMailCloudOutcomeFromUploadResults converts ingestion API per-item
// results into the source-message keyed shape expected by the sync adapter.
func AppleMailCloudOutcomeFromUploadResults(messages []localmail.Message, results []api.UploadResult, requestErr error) AppleMailCloudOutcome {
	outcome := AppleMailCloudOutcome{RequestErr: requestErr}
	if requestErr != nil {
		return outcome
	}
	sourceByClientID := make(map[string]string, len(messages))
	for _, message := range messages {
		if message.ClientMessageID != "" {
			sourceByClientID[message.ClientMessageID] = message.SourceMessageID
		}
	}
	for idx, result := range results {
		sourceMessageID := sourceByClientID[result.ClientMessageID]
		if sourceMessageID == "" && idx < len(messages) {
			sourceMessageID = messages[idx].SourceMessageID
		}
		outcome.ItemResults = append(outcome.ItemResults, AppleMailItemResult{
			SourceMessageID: sourceMessageID,
			Result:          string(appleMailWatermarkStatus(result.Status)),
		})
	}
	return outcome
}

func appleMailSourceStreamForRequest(request AppleMailSyncChunkRequest) (watermark.SourceStream, error) {
	account := strings.TrimSpace(request.SourceAccount)
	if account == "" {
		for _, message := range request.Messages {
			if strings.TrimSpace(message.SourceAccount) != "" {
				account = strings.TrimSpace(message.SourceAccount)
				break
			}
		}
	}
	mailboxID := strings.TrimSpace(request.SourceStreamID)
	if mailboxID == "" {
		mailboxID = request.ProposedCursor.MailboxID
	}
	if mailboxID == "" {
		mailboxID = request.PreviousCursor.MailboxID
	}
	if account == "" {
		return watermark.SourceStream{}, fmt.Errorf("%w: source account is required", watermark.ErrRecoverableLocalState)
	}
	if mailboxID == "" {
		return watermark.SourceStream{}, fmt.Errorf("%w: mailbox stream is required", watermark.ErrRecoverableLocalState)
	}
	return AppleMailSourceStream(account, mailboxID), nil
}

func appleMailCursorEnvelope(cursor localmail.AppleMailCursor) (watermark.CursorEnvelope, error) {
	envelope := watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "apple_mail",
		Values: map[string]string{
			"mailbox_id":             strings.TrimSpace(cursor.MailboxID),
			"highest_rowid":          strconv.FormatInt(cursor.HighestRowID, 10),
			"last_source_timestamp":  cursor.LastSourceTimestamp.UTC().Format(time.RFC3339Nano),
			"tie_breaker_message_id": strings.TrimSpace(cursor.TieBreakerMessageID),
		},
	}
	if cursor.IncludesCompoundParts {
		envelope.Values["includes_compound_parts"] = "true"
	}
	if envelope.Values["mailbox_id"] == "" || envelope.Values["tie_breaker_message_id"] == "" {
		return watermark.CursorEnvelope{}, fmt.Errorf("%w: apple_mail cursor requires mailbox_id and tie_breaker_message_id", watermark.ErrRecoverableLocalState)
	}
	return envelope, nil
}

func appleMailCursorFromEnvelope(envelope watermark.CursorEnvelope) (localmail.AppleMailCursor, error) {
	if envelope.Version == 0 {
		return localmail.AppleMailCursor{}, fmt.Errorf("%w: cursor version is required", watermark.ErrRecoverableLocalState)
	}
	rowID, err := strconv.ParseInt(envelope.Values["highest_rowid"], 10, 64)
	if err != nil {
		return localmail.AppleMailCursor{}, fmt.Errorf("%w: invalid highest_rowid: %v", watermark.ErrRecoverableLocalState, err)
	}
	timestamp, err := time.Parse(time.RFC3339Nano, envelope.Values["last_source_timestamp"])
	if err != nil {
		return localmail.AppleMailCursor{}, fmt.Errorf("%w: invalid last_source_timestamp: %v", watermark.ErrRecoverableLocalState, err)
	}
	return localmail.AppleMailCursor{
		MailboxID:             envelope.Values["mailbox_id"],
		HighestRowID:          rowID,
		LastSourceTimestamp:   timestamp,
		TieBreakerMessageID:   envelope.Values["tie_breaker_message_id"],
		IncludesCompoundParts: envelope.Values["includes_compound_parts"] == "true" || envelope.Values["mailbox_id"] != "",
	}, nil
}

func appleMailWatermarkItemResults(messages []localmail.Message, results []AppleMailItemResult) ([]watermark.ItemResult, error) {
	resultBySourceID := make(map[string]watermark.ItemResultStatus, len(results))
	for _, result := range results {
		status := watermark.ItemResultStatus(result.Result)
		if status == "" {
			status = watermark.ItemResultUnknown
		}
		resultBySourceID[result.SourceMessageID] = status
	}

	itemResults := make([]watermark.ItemResult, 0, len(messages))
	var unsafeErr error
	for _, message := range messages {
		status, ok := resultBySourceID[message.SourceMessageID]
		if !ok {
			status = watermark.ItemResultUnknown
		}
		itemResults = append(itemResults, watermark.ItemResult{
			SourceMessageID: message.SourceMessageID,
			Result:          status,
		})
		if appleMailUnsafeStatus(status) && unsafeErr == nil {
			unsafeErr = fmt.Errorf("%w: source_message_id %q result %q",
				ErrAppleMailSyncUnsafeOutcome,
				sanitizeAppleMailSyncDiagnostic(message.SourceMessageID),
				sanitizeAppleMailSyncDiagnostic(string(status)))
		}
	}
	return itemResults, unsafeErr
}

func sanitizeAppleMailSyncDiagnostic(input string) string {
	sanitized := appleMailSyncHeaderPattern.ReplaceAllString(input, "[redacted-header]")
	sanitized = appleMailSyncBearerTokenPattern.ReplaceAllString(sanitized, "[redacted-token]")
	sanitized = appleMailSyncPairingCodePattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	if looksLikeAppleMailSyncBodyDiagnostic(sanitized) {
		return "[redacted-mail-content]"
	}
	sanitized = strings.TrimSpace(sanitized)
	if sanitized == "" {
		return "[redacted]"
	}
	return sanitized
}

func looksLikeAppleMailSyncBodyDiagnostic(input string) bool {
	lowered := strings.ToLower(input)
	for _, signal := range []string{"body", "secret", "customer"} {
		if strings.Contains(lowered, signal) {
			return true
		}
	}
	return false
}

func appleMailWatermarkStatus(status api.UploadStatus) watermark.ItemResultStatus {
	switch status {
	case api.UploadStatusCreated:
		return watermark.ItemResultCreated
	case api.UploadStatusDuplicate:
		return watermark.ItemResultDuplicate
	case api.UploadStatusInvalid:
		return watermark.ItemResultInvalid
	case api.UploadStatusError:
		return watermark.ItemResultError
	default:
		return watermark.ItemResultUnknown
	}
}

func appleMailUnsafeStatus(status watermark.ItemResultStatus) bool {
	switch status {
	case watermark.ItemResultCreated, watermark.ItemResultDuplicate, watermark.ItemResultInvalid:
		return false
	default:
		return true
	}
}

func appleMailSourceStreamID(mailboxID string) string {
	mailboxID = strings.TrimSpace(mailboxID)
	if strings.HasPrefix(mailboxID, "mailbox:") {
		return mailboxID
	}
	return "mailbox:" + mailboxID
}
