package cloudsync

import "context"

// HTTPTransport adapts the configured cloud API URL and device token to the
// canonical communications batch endpoint.
type HTTPTransport struct {
	BaseURL       string
	TokenProvider TokenProvider
}

// UploadBatch sends a single bounded batch to POST /api/communications:batch.
func (t HTTPTransport) UploadBatch(context.Context, UploadBatchRequest) (UploadBatchResponse, error) {
	return UploadBatchResponse{}, ErrNotImplemented
}
