package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
)

func TestDeviceRoutesOwnAdminAndForbiddenCrossUserRevoke(t *testing.T) {
	normal := domain.User{ID: "user-1", CognitoSub: "sub-1", Role: domain.UserRoleUser, Active: true}
	admin := domain.User{ID: "admin-1", Role: domain.UserRoleSuperAdmin, Active: true}
	service := &fakeHTTPDeviceService{
		ownDevices:  []domain.SyncDevice{{ID: "own-device", UserID: normal.ID, Name: "MacBook"}},
		allDevices:  []domain.SyncDevice{{ID: "own-device", UserID: normal.ID}, {ID: "other-device", UserID: "user-2"}},
		pairingCode: domain.DevicePairingCode{ID: "pair-1", UserID: normal.ID, Code: "PAIR-CODE"},
	}

	router := NewRouter(Dependencies{Auth: &fakeAuth{actor: normal}, DeviceService: service})
	listOwn := perform(router, http.MethodGet, "/api/sync-devices", "")
	assertStatus(t, listOwn, http.StatusOK)
	assertJSONPath(t, listOwn, "devices.0.id", "own-device")

	createPairing := perform(router, http.MethodPost, "/api/sync-devices/pairing-codes", `{}`)
	assertStatus(t, createPairing, http.StatusCreated)
	assertJSONPath(t, createPairing, "pairing_code.code", "PAIR-CODE")

	service.revokeErr = devices.ErrForbidden
	crossRevoke := perform(router, http.MethodDelete, "/api/sync-devices/other-device", "")
	assertStatus(t, crossRevoke, http.StatusForbidden)

	service.revokeErr = nil
	router = NewRouter(Dependencies{Auth: &fakeAuth{actor: admin}, DeviceService: service})
	listAll := perform(router, http.MethodGet, "/api/admin/sync-devices", "")
	assertStatus(t, listAll, http.StatusOK)
	assertJSONPath(t, listAll, "devices.1.id", "other-device")

	adminRevoke := perform(router, http.MethodDelete, "/api/admin/sync-devices/other-device", "")
	assertStatus(t, adminRevoke, http.StatusNoContent)
}

func TestDeviceRoutesSyncIngestRequiresDeviceTokenAndDerivesOwner(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "token-owner"}}
	ingestionService := &fakeIngestionService{}
	router := NewRouter(Dependencies{DeviceAuth: NewDeviceBearerAuthenticator(deviceService), IngestionService: ingestionService})

	unauthorized := perform(router, http.MethodPost, "/api/communications:batch", `{"messages":[]}`)
	assertStatus(t, unauthorized, http.StatusUnauthorized)

	body := `{"messages":[{"client_message_id":"client-1","user_id":"submitted-owner","source_system":"apple_mail","source_message_id":"m-1"}]}`
	accepted := performWithHeader(router, http.MethodPost, "/api/communications:batch", body, "Authorization", "Bearer device-token")
	assertStatus(t, accepted, http.StatusOK)
	if ingestionService.owner != "token-owner" {
		t.Fatalf("IngestBatch owner = %q, want token-owner", ingestionService.owner)
	}
	if deviceService.rawToken != "device-token" {
		t.Fatalf("AuthenticateDeviceToken raw token = %q, want device-token", deviceService.rawToken)
	}
}

func TestDeviceRoutesCurrentDeviceRequiresDeviceToken(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "user-1"}}
	router := NewRouter(Dependencies{DeviceAuth: NewDeviceBearerAuthenticator(deviceService), DeviceService: deviceService})

	response := perform(router, http.MethodGet, "/api/sync-devices/current", "")

	assertStatus(t, response, http.StatusUnauthorized)
	if deviceService.checkCalls != 0 {
		t.Fatalf("CheckCurrentDevice calls = %d, want 0", deviceService.checkCalls)
	}
}

func TestDeviceRoutesCurrentDeviceReturnsAuthenticatedDevice(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{
		authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "user-1"},
		currentDevice:       domain.SyncDevice{ID: "device-1", UserID: "user-1", Name: "MacBook"},
	}
	router := NewRouter(Dependencies{DeviceAuth: NewDeviceBearerAuthenticator(deviceService), DeviceService: deviceService})

	response := performWithHeader(router, http.MethodGet, "/api/sync-devices/current", "", "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusOK)
	assertJSONPath(t, response, "device.id", "device-1")
	assertJSONPath(t, response, "device.user_id", "user-1")
	if deviceService.rawToken != "device-token" {
		t.Fatalf("AuthenticateDeviceToken raw token = %q, want device-token", deviceService.rawToken)
	}
	if deviceService.checkedDevice.ID != "device-1" {
		t.Fatalf("CheckCurrentDevice device = %#v, want authenticated device", deviceService.checkedDevice)
	}
}

func TestDeviceRoutesCurrentDeviceRejectsRevokedToken(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authErr: devices.ErrRevokedToken}
	router := NewRouter(Dependencies{DeviceAuth: NewDeviceBearerAuthenticator(deviceService), DeviceService: deviceService})

	response := performWithHeader(router, http.MethodGet, "/api/sync-devices/current", "", "Authorization", "Bearer revoked-token")

	assertStatus(t, response, http.StatusUnauthorized)
	if deviceService.checkCalls != 0 {
		t.Fatalf("CheckCurrentDevice calls = %d, want 0", deviceService.checkCalls)
	}
}

func TestDeviceRoutesRevokeCurrentDeviceRevokesAuthenticatedDevice(t *testing.T) {
	deviceService := &fakeHTTPDeviceService{authenticatedDevice: domain.SyncDevice{ID: "device-1", UserID: "user-1"}}
	router := NewRouter(Dependencies{DeviceAuth: NewDeviceBearerAuthenticator(deviceService), DeviceService: deviceService})

	response := performWithHeader(router, http.MethodDelete, "/api/sync-devices/current", "", "Authorization", "Bearer device-token")

	assertStatus(t, response, http.StatusNoContent)
	if deviceService.revokedCurrentDevice.ID != "device-1" {
		t.Fatalf("RevokeCurrentDevice device = %#v, want authenticated device", deviceService.revokedCurrentDevice)
	}
}

type fakeHTTPDeviceService struct {
	pairingCode          domain.DevicePairingCode
	exchangeResult       devices.ExchangeResult
	authenticatedDevice  domain.SyncDevice
	currentDevice        domain.SyncDevice
	ownDevices           []domain.SyncDevice
	allDevices           []domain.SyncDevice
	err                  error
	authErr              error
	revokeErr            error
	rawToken             string
	checkedDevice        domain.SyncDevice
	revokedCurrentDevice domain.SyncDevice
	checkCalls           int
}

func (f *fakeHTTPDeviceService) CreatePairingCode(_ context.Context, _ domain.User, _ devices.CreatePairingCodeInput) (domain.DevicePairingCode, error) {
	return f.pairingCode, f.err
}

func (f *fakeHTTPDeviceService) ExchangePairingCode(_ context.Context, code string, _ devices.DeviceMetadata) (devices.ExchangeResult, error) {
	if code == "" {
		return devices.ExchangeResult{}, devices.ErrInvalidPairingCode
	}
	return f.exchangeResult, f.err
}

func (f *fakeHTTPDeviceService) AuthenticateDeviceToken(_ context.Context, rawToken string) (domain.SyncDevice, error) {
	f.rawToken = rawToken
	if rawToken == "" {
		return domain.SyncDevice{}, devices.ErrInvalidToken
	}
	if f.authErr != nil {
		return domain.SyncDevice{}, f.authErr
	}
	if f.err != nil && !errors.Is(f.err, devices.ErrForbidden) {
		return domain.SyncDevice{}, f.err
	}
	return f.authenticatedDevice, nil
}

func (f *fakeHTTPDeviceService) CheckCurrentDevice(_ context.Context, device domain.SyncDevice) (domain.SyncDevice, error) {
	f.checkCalls++
	f.checkedDevice = device
	if f.err != nil {
		return domain.SyncDevice{}, f.err
	}
	if f.currentDevice.ID != "" {
		return f.currentDevice, nil
	}
	return device, nil
}

func (f *fakeHTTPDeviceService) ListOwnDevices(context.Context, domain.User) ([]domain.SyncDevice, error) {
	return f.ownDevices, f.err
}

func (f *fakeHTTPDeviceService) ListAllDevices(context.Context, domain.User) ([]domain.SyncDevice, error) {
	return f.allDevices, f.err
}

func (f *fakeHTTPDeviceService) RevokeDevice(context.Context, domain.User, domain.ID) error {
	return f.revokeErr
}

func (f *fakeHTTPDeviceService) RevokeCurrentDevice(_ context.Context, device domain.SyncDevice) error {
	f.revokedCurrentDevice = device
	return f.revokeErr
}
