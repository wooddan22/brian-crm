package watermark

import (
	"errors"
	"fmt"
)

// ErrNotImplemented marks scaffolded behavior whose public contract exists
// but whose implementation is intentionally deferred to feature phases.
var ErrNotImplemented = errors.New("local watermark store not implemented")

// ErrRecoverableLocalState marks malformed or incompatible local watermark
// state that must not silently reset or advance sync progress.
var ErrRecoverableLocalState = errors.New("recoverable local watermark state error")

// ErrStaleCursorConflict marks compare-and-swap attempts that no longer match
// the stream's current durable cursor.
var ErrStaleCursorConflict = errors.New("stale watermark cursor conflict")

// RecoverableLocalStateError wraps local cursor corruption or incompatibility
// so callers can distinguish state repair/retry paths from programming errors.
type RecoverableLocalStateError struct {
	Reason string
}

func (e *RecoverableLocalStateError) Error() string {
	if e == nil || e.Reason == "" {
		return ErrRecoverableLocalState.Error()
	}
	return fmt.Sprintf("%s: %s", ErrRecoverableLocalState, e.Reason)
}

func (e *RecoverableLocalStateError) Unwrap() error {
	return ErrRecoverableLocalState
}
