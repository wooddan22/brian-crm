package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

type Service struct {
	validator      Validator
	repository     Repository
	bootstrapEmail string
	now            func() time.Time
}

type AcceptInviteInput struct {
	Name    string
	Company string
	Phone   string
	Notes   string
}

func NewService(validator Validator, repository Repository, bootstrapEmail string, now func() time.Time) *Service {
	return &Service{validator: validator, repository: repository, bootstrapEmail: bootstrapEmail, now: now}
}

func (s *Service) AcceptInviteWithCognito(ctx context.Context, rawToken string, inviteToken string, input AcceptInviteInput) (domain.User, error) {
	if s == nil || s.validator == nil || s.repository == nil || strings.TrimSpace(rawToken) == "" {
		return domain.User{}, ErrUnauthorized
	}
	if strings.TrimSpace(inviteToken) == "" {
		return domain.User{}, users.ErrInviteInvalid
	}
	name := strings.TrimSpace(input.Name)
	phone := strings.TrimSpace(input.Phone)
	if name == "" || phone == "" {
		return domain.User{}, ErrValidation
	}
	claims, err := s.validator.ValidateIDToken(ctx, rawToken)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return domain.User{}, ErrInvalidToken
		}
		return domain.User{}, err
	}
	claimEmail := domain.NormalizeEmail(claims.Email)
	if claims.Subject == "" || claimEmail == "" || !claims.EmailVerified {
		return domain.User{}, ErrInvalidToken
	}
	invite, err := s.repository.FindInvitationByTokenHash(ctx, inviteToken)
	if err != nil {
		if errors.Is(err, users.ErrNotFound) || errors.Is(err, ErrAccountNotProvisioned) {
			return domain.User{}, users.ErrInviteInvalid
		}
		return domain.User{}, err
	}
	if invite.Status != domain.InvitationStatusPending {
		return domain.User{}, users.ErrInviteInvalid
	}
	now := time.Now().UTC()
	if s.now != nil {
		now = s.now().UTC()
	}
	if !now.Before(invite.ExpiresAt) {
		return domain.User{}, users.ErrInviteExpired
	}
	if claimEmail != domain.NormalizeEmail(invite.Email) {
		return domain.User{}, ErrInviteEmailMismatch
	}
	invite.AcceptedAt = &now
	invite.UpdatedAt = now
	return s.repository.AcceptInvitationWithCognito(ctx, invite, domain.User{
		Email:      domain.NormalizeEmail(invite.Email),
		CognitoSub: strings.TrimSpace(claims.Subject),
		Name:       name,
		Company:    input.Company,
		Phone:      phone,
		Notes:      input.Notes,
		Role:       invite.Role,
		Active:     true,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
}

func (s *Service) AuthenticateHuman(ctx context.Context, rawToken string) (domain.User, error) {
	if s == nil || s.validator == nil || s.repository == nil || strings.TrimSpace(rawToken) == "" {
		return domain.User{}, ErrUnauthorized
	}
	claims, err := s.validator.ValidateIDToken(ctx, rawToken)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return domain.User{}, ErrInvalidToken
		}
		return domain.User{}, err
	}
	user, err := s.repository.FindUserByCognitoSub(ctx, claims.Subject)
	if err == nil {
		if !user.Active {
			return domain.User{}, ErrUnauthorized
		}
		return user, nil
	}
	if !errors.Is(err, ErrAccountNotProvisioned) {
		return domain.User{}, err
	}
	return s.BootstrapIfAllowed(ctx, claims)
}
