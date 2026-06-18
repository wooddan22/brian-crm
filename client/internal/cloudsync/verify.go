package cloudsync

// Verifier validates successful HTTP responses and classifies item outcomes
// before any watermark or quarantine write is attempted.
type Verifier struct{}

// VerifyBatch validates one response against the submitted batch and reports
// whether the batch can safely advance after durable quarantine writes.
func (v Verifier) VerifyBatch([]Message, UploadBatchResponse) (VerifiedBatch, error) {
	return VerifiedBatch{}, ErrNotImplemented
}

// SanitizeDiagnostic removes sensitive local, message, auth, and header data
// before diagnostics reach progress, quarantine, or app-facing status surfaces.
func SanitizeDiagnostic(string) string {
	panic(ErrNotImplemented)
}
