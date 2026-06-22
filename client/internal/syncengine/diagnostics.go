package syncengine

import "context"

// DiagnosticSanitizer removes message bodies, bearer tokens, pairing codes,
// raw headers, and private local paths before any app-visible or persisted use.
type DiagnosticSanitizer interface {
	SanitizeDiagnostic(string) string
}

// StatusStore persists latest status plus bounded run/source support history.
type StatusStore interface {
	SaveStatus(context.Context, StatusSnapshot) error
	RecordRunSummary(context.Context, RunSummary) error
	LoadDiagnostics(context.Context, int) (DiagnosticsSnapshot, error)
}

// Redactor is the scaffold diagnostic sanitizer.
type Redactor struct{}

// SanitizeDiagnostic returns a support-safe diagnostic string.
func (Redactor) SanitizeDiagnostic(string) string {
	panic(ErrNotImplemented)
}

// MemoryStatusStore is a scaffold status-store slot for phase tests.
type MemoryStatusStore struct{}

// SaveStatus persists the latest app-visible run status.
func (MemoryStatusStore) SaveStatus(context.Context, StatusSnapshot) error {
	return ErrNotImplemented
}

// RecordRunSummary persists one terminal run summary and source summaries.
func (MemoryStatusStore) RecordRunSummary(context.Context, RunSummary) error {
	return ErrNotImplemented
}

// LoadDiagnostics loads latest status plus bounded support history.
func (MemoryStatusStore) LoadDiagnostics(context.Context, int) (DiagnosticsSnapshot, error) {
	return DiagnosticsSnapshot{}, ErrNotImplemented
}
