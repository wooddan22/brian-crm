package sourceaccess

import "errors"

// ErrNotImplemented marks full-disk-access scaffolds whose public contract is
// wired but whose behavior is intentionally deferred to implementation phases.
var ErrNotImplemented = errors.New("full disk access error UX not implemented")

var (
	// ErrSourceDataUnavailable marks a neutral missing-source condition, such as
	// a user who has no local Messages database or Mail store to check.
	ErrSourceDataUnavailable = errors.New("source data unavailable")
	// ErrUnsupportedSourceLayout marks a present but unsupported source layout
	// or schema.
	ErrUnsupportedSourceLayout = errors.New("unsupported source layout")
	// ErrTemporaryUnavailable marks a locked, busy, or otherwise transiently
	// unavailable source.
	ErrTemporaryUnavailable = errors.New("source temporarily unavailable")
)
