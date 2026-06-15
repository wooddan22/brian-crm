package httpapi

import (
	"context"
	"net/http"
	"strings"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/domain"
)

type Authenticator interface {
	Actor(r *http.Request) (domain.User, error)
}

type humanAuthService interface {
	AuthenticateHuman(ctx context.Context, rawToken string) (domain.User, error)
}

type humanBearerAuthenticator struct {
	service humanAuthService
}

func NewHumanBearerAuthenticator(service humanAuthService) Authenticator {
	return humanBearerAuthenticator{service: service}
}

func (a humanBearerAuthenticator) Actor(r *http.Request) (domain.User, error) {
	if a.service == nil {
		return domain.User{}, auth.ErrUnauthorized
	}
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return domain.User{}, auth.ErrUnauthorized
	}
	return a.service.AuthenticateHuman(r.Context(), parts[1])
}
