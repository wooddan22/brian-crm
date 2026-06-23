package syncengine

import "errors"

// ErrNotImplemented is returned by scaffold methods until implementation
// phases replace the contract-only bodies with behavior.
var ErrNotImplemented = errors.New("sync engine orchestration not implemented")
