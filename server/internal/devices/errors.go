package devices

import "errors"

var (
	ErrNotImplemented     = errors.New("not implemented")
	ErrInvalidPairingCode = errors.New("invalid pairing code")
	ErrExpiredPairingCode = errors.New("expired pairing code")
	ErrInvalidToken       = errors.New("invalid device token")
	ErrRevokedToken       = errors.New("revoked device token")
	ErrForbidden          = errors.New("forbidden")
	ErrValidation         = errors.New("validation error")
)
