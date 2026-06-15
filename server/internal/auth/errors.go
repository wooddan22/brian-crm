package auth

import "errors"

var (
	ErrUnauthorized          = errors.New("unauthorized")
	ErrInvalidToken          = errors.New("invalid token")
	ErrAccountNotProvisioned = errors.New("account not provisioned")
	ErrInvalidConfig         = errors.New("invalid auth config")
	ErrInviteEmailMismatch   = errors.New("invite email mismatch")
	ErrValidation            = errors.New("validation error")
	ErrNotImplemented        = errors.New("not implemented")
)
