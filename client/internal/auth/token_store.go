package auth

import "errors"

var (
	ErrUnsupportedTokenStore = errors.New("device token store unsupported on this platform")
	ErrDeviceTokenNotFound   = errors.New("device token not found")
)

type TokenStore interface {
	SaveDeviceToken(token string) error
	DeviceToken() (string, error)
	DeleteDeviceToken() error
}
