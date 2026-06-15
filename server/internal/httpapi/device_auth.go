package httpapi

import (
	"context"
	"net/http"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
)

type DeviceAuthenticator interface {
	Device(r *http.Request) (domain.SyncDevice, error)
}

type deviceAuthService interface {
	AuthenticateDeviceToken(ctx context.Context, rawToken string) (domain.SyncDevice, error)
}

type deviceBearerAuthenticator struct {
	service deviceAuthService
}

func NewDeviceBearerAuthenticator(service deviceAuthService) DeviceAuthenticator {
	return deviceBearerAuthenticator{service: service}
}

func (a deviceBearerAuthenticator) Device(r *http.Request) (domain.SyncDevice, error) {
	if a.service == nil {
		return domain.SyncDevice{}, devices.ErrInvalidToken
	}
	rawToken, ok := bearerToken(r)
	if !ok {
		return domain.SyncDevice{}, devices.ErrInvalidToken
	}
	return a.service.AuthenticateDeviceToken(r.Context(), rawToken)
}
