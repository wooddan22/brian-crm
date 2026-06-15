//go:build !darwin

package auth

type KeychainTokenStore struct {
	Service string
	Account string
}

func (s KeychainTokenStore) SaveDeviceToken(token string) error {
	return ErrUnsupportedTokenStore
}

func (s KeychainTokenStore) DeviceToken() (string, error) {
	return "", ErrUnsupportedTokenStore
}

func (s KeychainTokenStore) DeleteDeviceToken() error {
	return ErrUnsupportedTokenStore
}
