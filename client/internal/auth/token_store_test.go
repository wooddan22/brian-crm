package auth

import "testing"

type fakeTokenStore struct {
	token string
}

func (s *fakeTokenStore) SaveDeviceToken(token string) error {
	s.token = token
	return nil
}

func (s *fakeTokenStore) DeviceToken() (string, error) {
	if s.token == "" {
		return "", ErrDeviceTokenNotFound
	}
	return s.token, nil
}

func (s *fakeTokenStore) DeleteDeviceToken() error {
	s.token = ""
	return nil
}

func TestTokenStoreInterfaceSupportsSaveReadDelete(t *testing.T) {
	var store TokenStore = &fakeTokenStore{}

	if err := store.SaveDeviceToken("device-token"); err != nil {
		t.Fatalf("save token: %v", err)
	}
	got, err := store.DeviceToken()
	if err != nil {
		t.Fatalf("read token: %v", err)
	}
	if got != "device-token" {
		t.Fatalf("got token %q, want %q", got, "device-token")
	}

	if err := store.DeleteDeviceToken(); err != nil {
		t.Fatalf("delete token: %v", err)
	}
	if _, err := store.DeviceToken(); err == nil {
		t.Fatal("expected missing token error after delete")
	}
}
