package sync

import (
	"context"
	"errors"

	"salesdeal/client/internal/localmail"
	"salesdeal/client/internal/watermark"
)

var ErrIMessageSyncNotImplemented = errors.New("iMessage sync scaffold not implemented")
var ErrIMessageSyncUnsafeOutcome = errors.New("iMessage sync unsafe cloud outcome")
var ErrIMessageSyncMissingWatermarkStore = errors.New("iMessage sync watermark store is required")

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
	return IMessageSyncChunkResult{Cursor: request.PreviousCursor}, ErrIMessageSyncNotImplemented
}

// IMessageSourceStream maps the global iMessage stream to the durable
// watermark stream key used by the local watermark store.
func IMessageSourceStream(sourceAccount string) watermark.SourceStream {
	return watermark.SourceStream{
		SourceSystem:   "imessage",
		SourceAccount:  sourceAccount,
		SourceStreamID: "global",
	}
}
