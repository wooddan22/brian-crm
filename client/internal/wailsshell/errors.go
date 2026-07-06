package wailsshell

import "errors"

// ErrNotImplemented is returned by every Wails shell scaffold entrypoint until
// the corresponding implementation phase replaces the loud stub with behavior.
var ErrNotImplemented = errors.New("wails shell scaffold not implemented")
