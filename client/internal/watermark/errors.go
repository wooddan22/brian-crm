package watermark

import "errors"

// ErrNotImplemented marks scaffolded behavior whose public contract exists
// but whose implementation is intentionally deferred to feature phases.
var ErrNotImplemented = errors.New("local watermark store not implemented")

// ErrRecoverableLocalState marks malformed or incompatible local watermark
// state that must not silently reset or advance sync progress.
var ErrRecoverableLocalState = errors.New("recoverable local watermark state error")

// ErrStaleCursorConflict marks compare-and-swap attempts that no longer match
// the stream's current durable cursor.
var ErrStaleCursorConflict = errors.New("stale watermark cursor conflict")
