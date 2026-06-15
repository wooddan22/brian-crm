package users

import "errors"

var (
	ErrNotImplemented = errors.New("not implemented")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrForbidden      = errors.New("forbidden")
	ErrNotFound       = errors.New("not found")
	ErrDuplicateEmail = errors.New("duplicate email")
	ErrLastSuperAdmin = errors.New("last active super admin")
	ErrInviteExpired  = errors.New("invite expired")
	ErrInviteInvalid  = errors.New("invite invalid")
	ErrValidation     = errors.New("validation error")
)
