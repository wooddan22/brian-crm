package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
)

type DeviceService interface {
	CreatePairingCode(ctx context.Context, actor domain.User, input devices.CreatePairingCodeInput) (domain.DevicePairingCode, error)
	ExchangePairingCode(ctx context.Context, code string, metadata devices.DeviceMetadata) (devices.ExchangeResult, error)
	AuthenticateDeviceToken(ctx context.Context, rawToken string) (domain.SyncDevice, error)
	CheckCurrentDevice(ctx context.Context, device domain.SyncDevice) (domain.SyncDevice, error)
	ListOwnDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error)
	ListAllDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error)
	RevokeDevice(ctx context.Context, actor domain.User, deviceID domain.ID) error
	RevokeCurrentDevice(ctx context.Context, device domain.SyncDevice) error
}

func registerDeviceRoutes(mux *http.ServeMux, deps Dependencies) {
	handlers := deviceHandlers{deps: deps}
	mux.HandleFunc("GET /api/sync-devices", handlers.listOwnDevices)
	mux.HandleFunc("POST /api/sync-devices/pairing-codes", handlers.createPairingCode)
	mux.HandleFunc("GET /api/sync-devices/current", handlers.currentDevice)
	mux.HandleFunc("DELETE /api/sync-devices/current", handlers.revokeCurrentDevice)
	mux.HandleFunc("DELETE /api/sync-devices/{id}", handlers.revokeOwnDevice)
	mux.HandleFunc("GET /api/admin/sync-devices", handlers.listAllDevices)
	mux.HandleFunc("DELETE /api/admin/sync-devices/{id}", handlers.revokeAdminDevice)
	mux.HandleFunc("POST /api/sync-devices/pairing-codes:exchange", handlers.exchangePairingCode)
}

type deviceHandlers struct {
	deps Dependencies
}

func (h deviceHandlers) listOwnDevices(w http.ResponseWriter, r *http.Request) {
	actor, ok := userHandlers{deps: h.deps}.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	result, err := service.ListOwnDevices(r.Context(), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": deviceDTOs(result)})
}

func (h deviceHandlers) createPairingCode(w http.ResponseWriter, r *http.Request) {
	actor, ok := userHandlers{deps: h.deps}.actor(w, r)
	if !ok {
		return
	}
	var request createPairingCodeRequest
	if r.Body != nil && r.ContentLength != 0 && !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	code, err := service.CreatePairingCode(r.Context(), actor, devices.CreatePairingCodeInput{})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pairing_code": newPairingCodeDTO(code)})
}

func (h deviceHandlers) revokeOwnDevice(w http.ResponseWriter, r *http.Request) {
	h.revokeDevice(w, r, domain.ID(r.PathValue("id")))
}

func (h deviceHandlers) listAllDevices(w http.ResponseWriter, r *http.Request) {
	actor, ok := userHandlers{deps: h.deps}.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	result, err := service.ListAllDevices(r.Context(), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": deviceDTOs(result)})
}

func (h deviceHandlers) currentDevice(w http.ResponseWriter, r *http.Request) {
	device, ok := h.authenticatedDevice(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	result, err := service.CheckCurrentDevice(r.Context(), device)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": newDeviceDTO(result)})
}

func (h deviceHandlers) revokeCurrentDevice(w http.ResponseWriter, r *http.Request) {
	device, ok := h.authenticatedDevice(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	if err := service.RevokeCurrentDevice(r.Context(), device); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h deviceHandlers) revokeAdminDevice(w http.ResponseWriter, r *http.Request) {
	h.revokeDevice(w, r, domain.ID(r.PathValue("id")))
}

func (h deviceHandlers) revokeDevice(w http.ResponseWriter, r *http.Request, id domain.ID) {
	actor, ok := userHandlers{deps: h.deps}.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	if err := service.RevokeDevice(r.Context(), actor, id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h deviceHandlers) exchangePairingCode(w http.ResponseWriter, r *http.Request) {
	var request exchangePairingCodeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	result, err := service.ExchangePairingCode(r.Context(), request.Code, devices.DeviceMetadata{
		Name:       request.Name,
		Hostname:   request.Hostname,
		Platform:   request.Platform,
		AppVersion: request.AppVersion,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device": newDeviceDTO(result.Device),
		"token":  result.Token,
	})
}

func (h deviceHandlers) service(w http.ResponseWriter) (DeviceService, bool) {
	if h.deps.DeviceService == nil {
		writeError(w, http.StatusNotImplemented)
		return nil, false
	}
	return h.deps.DeviceService, true
}

func (h deviceHandlers) authenticatedDevice(w http.ResponseWriter, r *http.Request) (domain.SyncDevice, bool) {
	if h.deps.DeviceAuth == nil {
		writeError(w, http.StatusUnauthorized)
		return domain.SyncDevice{}, false
	}
	device, err := h.deps.DeviceAuth.Device(r)
	if err != nil {
		writeDeviceAuthError(w, err)
		return domain.SyncDevice{}, false
	}
	return device, true
}

type createPairingCodeRequest struct{}

type exchangePairingCodeRequest struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Hostname   string `json:"hostname"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version"`
}

type deviceDTO struct {
	ID         domain.ID  `json:"id"`
	UserID     domain.ID  `json:"user_id"`
	Name       string     `json:"name"`
	Hostname   string     `json:"hostname"`
	Platform   string     `json:"platform"`
	AppVersion string     `json:"app_version"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

type pairingCodeDTO struct {
	ID        domain.ID  `json:"id"`
	Code      string     `json:"code"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

func deviceDTOs(devices []domain.SyncDevice) []deviceDTO {
	result := make([]deviceDTO, 0, len(devices))
	for _, device := range devices {
		result = append(result, newDeviceDTO(device))
	}
	return result
}

func newDeviceDTO(device domain.SyncDevice) deviceDTO {
	return deviceDTO{
		ID:         device.ID,
		UserID:     device.UserID,
		Name:       device.Name,
		Hostname:   device.Hostname,
		Platform:   device.Platform,
		AppVersion: device.AppVersion,
		LastUsedAt: device.LastUsedAt,
		RevokedAt:  device.RevokedAt,
		CreatedAt:  timePtr(device.CreatedAt),
		UpdatedAt:  timePtr(device.UpdatedAt),
	}
}

func newPairingCodeDTO(code domain.DevicePairingCode) pairingCodeDTO {
	return pairingCodeDTO{
		ID:        code.ID,
		Code:      code.Code,
		ExpiresAt: timePtr(code.ExpiresAt),
		CreatedAt: timePtr(code.CreatedAt),
	}
}

func isDeviceClientError(err error) bool {
	return errors.Is(err, devices.ErrInvalidPairingCode) ||
		errors.Is(err, devices.ErrExpiredPairingCode) ||
		errors.Is(err, devices.ErrValidation)
}
