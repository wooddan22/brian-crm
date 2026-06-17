package sync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

var ErrIMessageSyncNotImplemented = errors.New("iMessage sync scaffold not implemented")
var ErrIMessageSyncUnsafeOutcome = errors.New("iMessage sync unsafe cloud outcome")
var ErrIMessageSyncSourceFailure = errors.New("iMessage sync source failure")
var ErrIMessageSyncMissingWatermarkStore = errors.New("iMessage sync watermark store is required")

var (
	iMessageSyncBearerTokenPattern = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	iMessageSyncPairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9._-]+`)
	iMessageSyncLocalPathPattern   = regexp.MustCompile(`(?i)(/Users/[^[:space:]]+|~/Library/Messages/[^[:space:]]*)`)
)

// IMessageSyncChunkRequest describes one iMessage upload outcome and proposed
// global cursor advancement. Implementations must advance progress only when
// every item before the proposed cursor is safe.
type IMessageSyncChunkRequest struct {
	Store          watermark.Store
	SourceAccount  string
	SourceStreamID string
	Communications []localmail.IMessageCommunication
	PreviousCursor localmail.IMessageCursor
	ProposedCursor localmail.IMessageCursor
	Cloud          IMessageCloudOutcome
	Quarantines    []watermark.QuarantineRecord
	ScanErr        error
}

// IMessageCloudOutcome is the observable ingestion result for one attempted
// iMessage chunk upload.
type IMessageCloudOutcome struct {
	ItemResults []IMessageItemResult
	RequestErr  error
}

// IMessageItemResult maps one uploaded source message to a cloud result.
type IMessageItemResult struct {
	SourceMessageID string
	Result          string
}

// IMessageSyncChunkResult reports whether durable iMessage progress moved.
type IMessageSyncChunkResult struct {
	WatermarkAdvanced bool
	Cursor            localmail.IMessageCursor
}

// RunIMessageSyncChunk applies cloud item outcomes to the iMessage cursor
// boundary. It must reject unsafe advancement on request failures or unsafe
// item failures.
func RunIMessageSyncChunk(ctx context.Context, request IMessageSyncChunkRequest) (IMessageSyncChunkResult, error) {
	if err := ctx.Err(); err != nil {
		return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	if request.Store == nil {
		return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, ErrIMessageSyncMissingWatermarkStore
	}

	stream := iMessageSourceStreamForRequest(request)
	previousEnvelope, err := iMessageCursorEnvelope(request.PreviousCursor)
	if err != nil {
		return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, err
	}
	proposedEnvelope, err := iMessageCursorEnvelope(request.ProposedCursor)
	if err != nil {
		return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, err
	}

	if request.ScanErr != nil {
		return IMessageSyncChunkResult{Cursor: request.PreviousCursor},
			fmt.Errorf("%w: %s", ErrIMessageSyncSourceFailure, sanitizeIMessageSyncDiagnostic(request.ScanErr.Error()))
	}

	itemResults, unsafeErr := iMessageWatermarkItemResults(request.Communications, request.Cloud.ItemResults)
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
			if decoded, decodeErr := iMessageCursorFromEnvelope(advance.Cursor); decodeErr == nil {
				cursor = decoded
			}
		}
		return IMessageSyncChunkResult{Cursor: cursor}, err
	}
	cursor := request.PreviousCursor
	if advance.Cursor.Version != 0 {
		decoded, err := iMessageCursorFromEnvelope(advance.Cursor)
		if err != nil {
			return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, err
		}
		cursor = decoded
	}
	result := IMessageSyncChunkResult{
		WatermarkAdvanced: advance.Advanced,
		Cursor:            cursor,
	}
	if request.Cloud.RequestErr != nil {
		return result, fmt.Errorf("%w: %s", ErrIMessageSyncUnsafeOutcome, sanitizeIMessageSyncDiagnostic(request.Cloud.RequestErr.Error()))
	}
	if unsafeErr != nil {
		return result, unsafeErr
	}
	return result, nil
}

// IMessageSourceStream maps the global iMessage stream to the durable
// watermark stream key used by the local watermark store.
func IMessageSourceStream(sourceAccount string) watermark.SourceStream {
	return watermark.SourceStream{
		SourceSystem:   "imessage",
		SourceAccount:  strings.TrimSpace(sourceAccount),
		SourceStreamID: "global",
	}
}

func iMessageSourceStreamForRequest(request IMessageSyncChunkRequest) watermark.SourceStream {
	account := strings.TrimSpace(request.SourceAccount)
	if account == "" {
		for _, communication := range request.Communications {
			if strings.TrimSpace(communication.SourceAccount) != "" {
				account = strings.TrimSpace(communication.SourceAccount)
				break
			}
		}
	}
	if account == "" {
		account = "local-device:imessage"
	}
	return IMessageSourceStream(account)
}

func iMessageCursorEnvelope(cursor localmail.IMessageCursor) (watermark.CursorEnvelope, error) {
	tieBreaker := strings.TrimSpace(cursor.TieBreakerIdentity)
	if tieBreaker == "" {
		return watermark.CursorEnvelope{}, fmt.Errorf("%w: imessage cursor requires tie_breaker_identity", watermark.ErrRecoverableLocalState)
	}
	timestamp := cursor.LastSourceTimestamp
	if timestamp.IsZero() {
		timestamp = time.Unix(0, 0).UTC()
	}
	return watermark.CursorEnvelope{
		Version:      1,
		SourceSystem: "imessage",
		Values: map[string]string{
			"stream_identity":       "global",
			"highest_message_rowid": strconv.FormatInt(cursor.HighestRowID, 10),
			"last_source_timestamp": timestamp.UTC().Format(time.RFC3339Nano),
			"source_guid":           tieBreaker,
			"tie_breaker_identity":  tieBreaker,
		},
	}, nil
}

func iMessageCursorFromEnvelope(envelope watermark.CursorEnvelope) (localmail.IMessageCursor, error) {
	if envelope.Version == 0 {
		return localmail.IMessageCursor{}, fmt.Errorf("%w: cursor version is required", watermark.ErrRecoverableLocalState)
	}
	rowID, err := strconv.ParseInt(envelope.Values["highest_message_rowid"], 10, 64)
	if err != nil {
		return localmail.IMessageCursor{}, fmt.Errorf("%w: invalid highest_message_rowid: %v", watermark.ErrRecoverableLocalState, err)
	}
	timestamp, err := time.Parse(time.RFC3339Nano, envelope.Values["last_source_timestamp"])
	if err != nil {
		return localmail.IMessageCursor{}, fmt.Errorf("%w: invalid last_source_timestamp: %v", watermark.ErrRecoverableLocalState, err)
	}
	tieBreaker := envelope.Values["tie_breaker_identity"]
	if tieBreaker == "" {
		tieBreaker = envelope.Values["source_guid"]
	}
	if strings.TrimSpace(tieBreaker) == "" {
		return localmail.IMessageCursor{}, fmt.Errorf("%w: cursor tie_breaker_identity is required", watermark.ErrRecoverableLocalState)
	}
	return localmail.IMessageCursor{
		HighestRowID:        rowID,
		LastSourceTimestamp: timestamp,
		TieBreakerIdentity:  tieBreaker,
	}, nil
}

func iMessageWatermarkItemResults(communications []localmail.IMessageCommunication, results []IMessageItemResult) ([]watermark.ItemResult, error) {
	resultBySourceID := make(map[string]watermark.ItemResultStatus, len(results))
	for _, result := range results {
		status := watermark.ItemResultStatus(result.Result)
		if status == "" {
			status = watermark.ItemResultUnknown
		}
		resultBySourceID[result.SourceMessageID] = status
	}

	itemResults := make([]watermark.ItemResult, 0, len(communications))
	var unsafeErr error
	for _, communication := range communications {
		status, ok := resultBySourceID[communication.SourceMessageID]
		if !ok {
			status = watermark.ItemResultUnknown
		}
		itemResults = append(itemResults, watermark.ItemResult{
			SourceMessageID: communication.SourceMessageID,
			Result:          status,
		})
		if iMessageUnsafeStatus(status) && unsafeErr == nil {
			unsafeErr = fmt.Errorf("%w: source_message_id %q result %q",
				ErrIMessageSyncUnsafeOutcome,
				sanitizeIMessageSyncDiagnostic(communication.SourceMessageID),
				sanitizeIMessageSyncDiagnostic(string(status)))
		}
	}
	return itemResults, unsafeErr
}

func iMessageUnsafeStatus(status watermark.ItemResultStatus) bool {
	switch status {
	case watermark.ItemResultCreated, watermark.ItemResultDuplicate, watermark.ItemResultInvalid:
		return false
	default:
		return true
	}
}

func sanitizeIMessageSyncDiagnostic(input string) string {
	sanitized := strings.TrimSpace(input)
	if sanitized == "" {
		return "[redacted]"
	}
	sanitized = iMessageSyncBearerTokenPattern.ReplaceAllString(sanitized, "[redacted-token]")
	sanitized = iMessageSyncPairingCodePattern.ReplaceAllString(sanitized, "[redacted-pairing-code]")
	sanitized = iMessageSyncLocalPathPattern.ReplaceAllString(sanitized, "[redacted-path]")
	if looksLikePrivateIMessageSyncDiagnostic(sanitized) {
		return "[redacted-sync-diagnostic]"
	}
	return sanitized
}

func looksLikePrivateIMessageSyncDiagnostic(input string) bool {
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
