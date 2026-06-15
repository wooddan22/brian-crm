package auth

import (
	"context"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
)

func (s *Service) BootstrapIfAllowed(ctx context.Context, claims Claims) (domain.User, error) {
	if s == nil || s.repository == nil {
		return domain.User{}, ErrUnauthorized
	}
	bootstrapEmail := domain.NormalizeEmail(s.bootstrapEmail)
	claimEmail := domain.NormalizeEmail(claims.Email)
	if claims.Subject == "" || claimEmail == "" || !claims.EmailVerified {
		return domain.User{}, ErrInvalidToken
	}
	if bootstrapEmail == "" || !strings.EqualFold(claimEmail, bootstrapEmail) {
		return domain.User{}, ErrAccountNotProvisioned
	}
	count, err := s.repository.CountActiveSuperAdmins(ctx)
	if err != nil {
		return domain.User{}, err
	}
	if count > 0 {
		return domain.User{}, ErrAccountNotProvisioned
	}
	claims.Email = claimEmail
	now := time.Now().UTC()
	if s.now != nil {
		now = s.now().UTC()
	}
	user, err := s.repository.BootstrapSuperAdminIfNone(ctx, claims, now)
	if err != nil {
		return domain.User{}, err
	}
	if !user.Active {
		return domain.User{}, ErrUnauthorized
	}
	return user, nil
}
