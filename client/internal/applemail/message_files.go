package applemail

import "context"

// MessageFileReader reads one local Apple Mail message file without invoking
// Apple Mail automation, remote fetch, or filesystem writes.
type MessageFileReader interface {
	ReadMessageFile(context.Context, MessageFileRequest) (MessageFileResult, error)
}

// EMLXReader is the scaffold slot for local Apple Mail `.emlx` body/header
// extraction.
type EMLXReader struct{}

// ReadMessageFile returns local-only body and safe header content for one
// Apple Mail message file.
func (EMLXReader) ReadMessageFile(ctx context.Context, request MessageFileRequest) (MessageFileResult, error) {
	if err := ctx.Err(); err != nil {
		return MessageFileResult{}, err
	}
	return MessageFileResult{}, ErrNotImplemented
}
