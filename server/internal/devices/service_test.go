package devices

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
)

func TestServiceCreatePairingCodeForActiveLinkedUser(t *testing.T) {
	now := fixedDeviceTime()
	repo := newFakeDeviceRepository()
	service := NewService(repo, sequenceGenerator{"pair-code"}, prefixHasher{}, staticClock{now: now}, 0)
	actor := domain.User{ID: "user-1", CognitoSub: "sub-1", Active: true}

	code, err := service.CreatePairingCode(context.Background(), actor, CreatePairingCodeInput{})
	if err != nil {
		t.Fatalf("CreatePairingCode() error = %v", err)
	}
	if code.Code != "pair-code" || code.CodeHash != "hash:pair-code" || code.UserID != actor.ID {
		t.Fatalf("pairing code = %#v, want raw code returned and hash persisted for actor", code)
	}
	if !code.ExpiresAt.Equal(now.Add(DefaultPairingCodeLifetime)) {
		t.Fatalf("ExpiresAt = %v, want %v", code.ExpiresAt, now.Add(DefaultPairingCodeLifetime))
	}
	if stored := repo.pairingCodes["hash:pair-code"]; stored.Code != "" || stored.CodeHash != "hash:pair-code" {
		t.Fatalf("stored code = %#v, want only hash stored", stored)
	}
}

func TestServiceExchangePairingCodeReturnsRawTokenOnceAndStoresHash(t *testing.T) {
	now := fixedDeviceTime()
	repo := newFakeDeviceRepository()
	repo.pairingCodes["hash:pair-code"] = domain.DevicePairingCode{
		ID:        "pair-1",
		UserID:    "user-1",
		CodeHash:  "hash:pair-code",
		CreatedAt: now.Add(-time.Minute),
		ExpiresAt: now.Add(time.Minute),
	}
	service := NewService(repo, sequenceGenerator{"raw-device-token"}, prefixHasher{}, staticClock{now: now}, 0)

	result, err := service.ExchangePairingCode(context.Background(), "pair-code", DeviceMetadata{Name: "MacBook", Hostname: "mac.local", Platform: "darwin", AppVersion: "1.2.3"})
	if err != nil {
		t.Fatalf("ExchangePairingCode() error = %v", err)
	}
	if result.Token != "raw-device-token" {
		t.Fatalf("Token = %q, want raw token returned once", result.Token)
	}
	if result.Device.TokenHash != "hash:raw-device-token" || result.Device.TokenHash == result.Token {
		t.Fatalf("device token hash = %q, token = %q", result.Device.TokenHash, result.Token)
	}
	if repo.devices[result.Device.ID].TokenHash != "hash:raw-device-token" {
		t.Fatalf("stored device = %#v, want hashed token only", repo.devices[result.Device.ID])
	}
	if repo.pairingCodes["hash:pair-code"].ConsumedAt == nil {
		t.Fatal("pairing code was not consumed")
	}
}

func TestServiceRejectsPairingCodesOlderThanTenMinutes(t *testing.T) {
	now := fixedDeviceTime()
	repo := newFakeDeviceRepository()
	repo.pairingCodes["hash:old-code"] = domain.DevicePairingCode{
		ID:        "pair-1",
		UserID:    "user-1",
		CodeHash:  "hash:old-code",
		CreatedAt: now.Add(-11 * time.Minute),
		ExpiresAt: now.Add(-time.Minute),
	}
	service := NewService(repo, sequenceGenerator{"token"}, prefixHasher{}, staticClock{now: now}, 0)

	_, err := service.ExchangePairingCode(context.Background(), "old-code", DeviceMetadata{})
	if !errors.Is(err, ErrExpiredPairingCode) {
		t.Fatalf("ExchangePairingCode() error = %v, want %v", err, ErrExpiredPairingCode)
	}
}

func TestServicePairingCodeExpiryBoundary(t *testing.T) {
	now := fixedDeviceTime()
	tests := []struct {
		name      string
		expiresAt time.Time
		wantErr   error
	}{
		{name: "exact boundary rejected", expiresAt: now, wantErr: ErrExpiredPairingCode},
		{name: "just before boundary accepted", expiresAt: now.Add(time.Nanosecond)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeDeviceRepository()
			repo.pairingCodes["hash:code"] = domain.DevicePairingCode{ID: "pair-1", UserID: "user-1", CodeHash: "hash:code", CreatedAt: now.Add(-time.Minute), ExpiresAt: tt.expiresAt}
			service := NewService(repo, sequenceGenerator{"token"}, prefixHasher{}, staticClock{now: now}, 0)

			_, err := service.ExchangePairingCode(context.Background(), "code", DeviceMetadata{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ExchangePairingCode() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestServiceRevokedDeviceTokensCannotAuthenticate(t *testing.T) {
	now := fixedDeviceTime()
	revokedAt := now.Add(-time.Minute)
	repo := newFakeDeviceRepository()
	repo.devices["device-1"] = domain.SyncDevice{ID: "device-1", UserID: "user-1", TokenHash: "hash:raw-token", RevokedAt: &revokedAt}
	service := NewService(repo, sequenceGenerator{}, prefixHasher{}, staticClock{now: now}, 0)

	_, err := service.AuthenticateDeviceToken(context.Background(), "raw-token")
	if !errors.Is(err, ErrRevokedToken) {
		t.Fatalf("AuthenticateDeviceToken() error = %v, want %v", err, ErrRevokedToken)
	}
}

func TestServiceCheckCurrentDeviceReturnsAuthenticatedDevice(t *testing.T) {
	now := fixedDeviceTime()
	device := domain.SyncDevice{
		ID:         "device-1",
		UserID:     "user-1",
		TokenHash:  "hash:raw-token",
		LastUsedAt: &now,
		UpdatedAt:  now,
	}
	service := NewService(newFakeDeviceRepository(), sequenceGenerator{}, prefixHasher{}, staticClock{now: now}, 0)

	got, err := service.CheckCurrentDevice(context.Background(), device)
	if err != nil {
		t.Fatalf("CheckCurrentDevice() error = %v", err)
	}
	if got.ID != device.ID || got.UserID != device.UserID || got.LastUsedAt == nil || !got.LastUsedAt.Equal(now) {
		t.Fatalf("CheckCurrentDevice() = %#v, want authenticated device returned", got)
	}
}

func TestServiceCheckCurrentDeviceRejectsRevokedAuthenticatedDevice(t *testing.T) {
	now := fixedDeviceTime()
	revokedAt := now.Add(-time.Minute)
	service := NewService(newFakeDeviceRepository(), sequenceGenerator{}, prefixHasher{}, staticClock{now: now}, 0)

	_, err := service.CheckCurrentDevice(context.Background(), domain.SyncDevice{ID: "device-1", UserID: "user-1", RevokedAt: &revokedAt})
	if !errors.Is(err, ErrRevokedToken) {
		t.Fatalf("CheckCurrentDevice() error = %v, want %v", err, ErrRevokedToken)
	}
}

func TestServiceRevokeCurrentDeviceRevokesAuthenticatedDevice(t *testing.T) {
	now := fixedDeviceTime()
	repo := newFakeDeviceRepository()
	repo.devices["device-1"] = domain.SyncDevice{ID: "device-1", UserID: "user-1", TokenHash: "hash:raw-token", CreatedAt: now.Add(-time.Hour)}
	service := NewService(repo, sequenceGenerator{}, prefixHasher{}, staticClock{now: now}, 0)

	if err := service.RevokeCurrentDevice(context.Background(), domain.SyncDevice{ID: "device-1", UserID: "user-1"}); err != nil {
		t.Fatalf("RevokeCurrentDevice() error = %v", err)
	}
	revokedAt := repo.devices["device-1"].RevokedAt
	if revokedAt == nil || !revokedAt.Equal(now) {
		t.Fatalf("RevokedAt = %v, want %v", revokedAt, now)
	}
}

func TestServiceRevokeCurrentDeviceRejectsMissingDeviceIdentity(t *testing.T) {
	service := NewService(newFakeDeviceRepository(), sequenceGenerator{}, prefixHasher{}, staticClock{now: fixedDeviceTime()}, 0)

	err := service.RevokeCurrentDevice(context.Background(), domain.SyncDevice{})
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("RevokeCurrentDevice() error = %v, want %v", err, ErrInvalidToken)
	}
}

func TestServiceOwnAndAdminAuthorization(t *testing.T) {
	now := fixedDeviceTime()
	repo := newFakeDeviceRepository()
	repo.devices["own"] = domain.SyncDevice{ID: "own", UserID: "user-1", TokenHash: "hash:own", CreatedAt: now}
	repo.devices["other"] = domain.SyncDevice{ID: "other", UserID: "user-2", TokenHash: "hash:other", CreatedAt: now}
	service := NewService(repo, sequenceGenerator{}, prefixHasher{}, staticClock{now: now}, 0)
	normal := domain.User{ID: "user-1", CognitoSub: "sub-1", Active: true, Role: domain.UserRoleUser}
	admin := domain.User{ID: "admin-1", Active: true, Role: domain.UserRoleSuperAdmin}

	own, err := service.ListOwnDevices(context.Background(), normal)
	if err != nil {
		t.Fatalf("ListOwnDevices() error = %v", err)
	}
	if len(own) != 1 || own[0].ID != "own" {
		t.Fatalf("own devices = %#v, want only user's device", own)
	}
	if err := service.RevokeDevice(context.Background(), normal, "other"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("normal user RevokeDevice(other) error = %v, want %v", err, ErrForbidden)
	}
	all, err := service.ListAllDevices(context.Background(), admin)
	if err != nil {
		t.Fatalf("ListAllDevices() error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("admin devices = %#v, want all devices", all)
	}
	if err := service.RevokeDevice(context.Background(), admin, "other"); err != nil {
		t.Fatalf("admin RevokeDevice(other) error = %v", err)
	}
}

func fixedDeviceTime() time.Time {
	return time.Date(2026, 6, 9, 12, 0, 0, 0, time.UTC)
}

type staticClock struct {
	now time.Time
}

func (c staticClock) Now() time.Time {
	return c.now
}

type sequenceGenerator []string

func (g sequenceGenerator) GenerateToken() (string, error) {
	if len(g) == 0 {
		return "", fmt.Errorf("no token configured")
	}
	return g[0], nil
}

type prefixHasher struct{}

func (prefixHasher) HashToken(raw string) (string, error) {
	return "hash:" + raw, nil
}

type fakeDeviceRepository struct {
	pairingCodes map[string]domain.DevicePairingCode
	devices      map[domain.ID]domain.SyncDevice
	nextDeviceID int
}

func newFakeDeviceRepository() *fakeDeviceRepository {
	return &fakeDeviceRepository{pairingCodes: map[string]domain.DevicePairingCode{}, devices: map[domain.ID]domain.SyncDevice{}, nextDeviceID: 1}
}

func (f *fakeDeviceRepository) CreatePairingCode(_ context.Context, code domain.DevicePairingCode) (domain.DevicePairingCode, error) {
	if code.ID == "" {
		code.ID = domain.ID(fmt.Sprintf("pair-%d", len(f.pairingCodes)+1))
	}
	stored := code
	stored.Code = ""
	f.pairingCodes[code.CodeHash] = stored
	return code, nil
}

func (f *fakeDeviceRepository) FindPairingCodeByCodeHash(_ context.Context, codeHash string) (domain.DevicePairingCode, error) {
	code, ok := f.pairingCodes[codeHash]
	if !ok {
		return domain.DevicePairingCode{}, ErrInvalidPairingCode
	}
	return code, nil
}

func (f *fakeDeviceRepository) ConsumePairingCodeAndCreateDevice(_ context.Context, codeHash string, now time.Time, device domain.SyncDevice) (domain.SyncDevice, error) {
	code, ok := f.pairingCodes[codeHash]
	if !ok || code.ConsumedAt != nil {
		return domain.SyncDevice{}, ErrInvalidPairingCode
	}
	if !now.Before(code.ExpiresAt) {
		return domain.SyncDevice{}, ErrExpiredPairingCode
	}
	if device.ID == "" {
		device.ID = domain.ID(fmt.Sprintf("device-%d", f.nextDeviceID))
		f.nextDeviceID++
	}
	device.UserID = code.UserID
	f.devices[device.ID] = device
	code.ConsumedAt = &now
	code.ConsumedDeviceID = &device.ID
	f.pairingCodes[codeHash] = code
	return device, nil
}

func (f *fakeDeviceRepository) FindDeviceByTokenHash(_ context.Context, tokenHash string) (domain.SyncDevice, error) {
	for _, device := range f.devices {
		if device.TokenHash == tokenHash {
			return device, nil
		}
	}
	return domain.SyncDevice{}, ErrInvalidToken
}

func (f *fakeDeviceRepository) UpdateDeviceLastUsed(_ context.Context, deviceID domain.ID, lastUsedAt time.Time) error {
	device := f.devices[deviceID]
	device.LastUsedAt = &lastUsedAt
	device.UpdatedAt = lastUsedAt
	f.devices[deviceID] = device
	return nil
}

func (f *fakeDeviceRepository) ListDevicesByUser(_ context.Context, userID domain.ID) ([]domain.SyncDevice, error) {
	var result []domain.SyncDevice
	for _, device := range f.devices {
		if device.UserID == userID {
			result = append(result, device)
		}
	}
	return result, nil
}

func (f *fakeDeviceRepository) ListAllDevices(context.Context) ([]domain.SyncDevice, error) {
	result := make([]domain.SyncDevice, 0, len(f.devices))
	for _, device := range f.devices {
		result = append(result, device)
	}
	return result, nil
}

func (f *fakeDeviceRepository) FindDeviceByID(_ context.Context, deviceID domain.ID) (domain.SyncDevice, error) {
	device, ok := f.devices[deviceID]
	if !ok {
		return domain.SyncDevice{}, ErrValidation
	}
	return device, nil
}

func (f *fakeDeviceRepository) RevokeDevice(_ context.Context, deviceID domain.ID, revokedAt time.Time) error {
	device, ok := f.devices[deviceID]
	if !ok {
		return ErrValidation
	}
	device.RevokedAt = &revokedAt
	device.UpdatedAt = revokedAt
	f.devices[deviceID] = device
	return nil
}
