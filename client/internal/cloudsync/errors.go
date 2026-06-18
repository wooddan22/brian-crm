package cloudsync

import "errors"

// ErrNotImplemented is returned by scaffolded cloud sync surfaces until a
// phase implementation replaces the loud stub with real behavior.
var ErrNotImplemented = errors.New("cloud sync client not implemented")
