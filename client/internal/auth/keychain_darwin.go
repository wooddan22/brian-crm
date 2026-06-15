//go:build darwin

package auth

import (
	"fmt"
	"os/exec"
	"strings"
)

type KeychainTokenStore struct {
	Service string
	Account string
}

func (s KeychainTokenStore) SaveDeviceToken(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrDeviceTokenNotFound
	}
	output, err := exec.Command("/usr/bin/security", "add-generic-password", "-U", "-s", s.service(), "-a", s.account(), "-w", token).CombinedOutput()
	if err != nil {
		return fmt.Errorf("save device token to Keychain: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (s KeychainTokenStore) DeviceToken() (string, error) {
	output, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", s.service(), "-a", s.account(), "-w").CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "could not be found") {
			return "", ErrDeviceTokenNotFound
		}
		return "", fmt.Errorf("read device token from Keychain: %w: %s", err, strings.TrimSpace(string(output)))
	}
	token := strings.TrimSpace(string(output))
	if token == "" {
		return "", ErrDeviceTokenNotFound
	}
	return token, nil
}

func (s KeychainTokenStore) DeleteDeviceToken() error {
	output, err := exec.Command("/usr/bin/security", "delete-generic-password", "-s", s.service(), "-a", s.account()).CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "could not be found") {
			return ErrDeviceTokenNotFound
		}
		return fmt.Errorf("delete device token from Keychain: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (s KeychainTokenStore) service() string {
	if strings.TrimSpace(s.Service) == "" {
		return "brian-crm-sync-client"
	}
	return s.Service
}

func (s KeychainTokenStore) account() string {
	if strings.TrimSpace(s.Account) == "" {
		return "device-token"
	}
	return s.Account
}
