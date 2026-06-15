package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
)

const inviteLifetime = 7 * 24 * time.Hour

type Service struct {
	repository Repository
	mailer     Mailer
	sessions   SessionManager
	clock      Clock
}

type CreateUserInput struct {
	Email   string
	Name    string
	Company string
	Phone   string
	Notes   string
	Role    domain.UserRole
	Active  bool
}

type InviteUserInput struct {
	Email string
	Role  domain.UserRole
}

type AcceptInviteInput struct {
	Name     string
	Company  string
	Phone    string
	Notes    string
	Password string
}

type UpdateUserInput struct {
	Email   string
	Name    string
	Company string
	Phone   string
	Notes   string
	Role    *domain.UserRole
	Active  *bool
}

type UpdateOwnProfileInput struct {
	Name    string
	Company string
	Phone   string
	Notes   string
}

func NewService(repository Repository, mailer Mailer, sessions SessionManager, clock Clock) *Service {
	return &Service{
		repository: repository,
		mailer:     mailer,
		sessions:   sessions,
		clock:      clock,
	}
}

func (s *Service) ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return nil, err
	}
	return s.repository.ListUsers(ctx)
}

func (s *Service) CreateUser(ctx context.Context, actor domain.User, input CreateUserInput) (domain.User, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return domain.User{}, err
	}

	email, err := normalizeValidEmail(input.Email)
	if err != nil {
		return domain.User{}, err
	}
	role := normalizeRole(input.Role)
	if !validRole(role) {
		return domain.User{}, ErrValidation
	}
	if err := s.ensureEmailAvailable(ctx, email); err != nil {
		return domain.User{}, err
	}

	now := s.clock.Now()
	return s.repository.CreateUser(ctx, domain.User{
		Email:     email,
		Name:      input.Name,
		Company:   input.Company,
		Phone:     input.Phone,
		Notes:     input.Notes,
		Role:      role,
		Active:    input.Active,
		CreatedAt: now,
		UpdatedAt: now,
	})
}

func (s *Service) InviteUser(ctx context.Context, actor domain.User, input InviteUserInput) (domain.Invitation, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return domain.Invitation{}, err
	}

	email, err := normalizeValidEmail(input.Email)
	if err != nil {
		return domain.Invitation{}, err
	}
	role := normalizeRole(input.Role)
	if !validRole(role) {
		return domain.Invitation{}, ErrValidation
	}
	if err := s.ensureEmailAvailable(ctx, email); err != nil {
		return domain.Invitation{}, err
	}
	if _, err := s.repository.FindPendingInvitationByEmail(ctx, email); err == nil {
		return domain.Invitation{}, ErrDuplicateEmail
	} else if !errors.Is(err, ErrNotFound) {
		return domain.Invitation{}, err
	}

	tokenHash, err := newInviteTokenHash()
	if err != nil {
		return domain.Invitation{}, err
	}
	now := s.clock.Now()
	invite, err := s.repository.CreateInvitation(ctx, domain.Invitation{
		Email:           email,
		Role:            role,
		TokenHash:       tokenHash,
		InvitedByUserID: actor.ID,
		Status:          domain.InvitationStatusPending,
		CreatedAt:       now,
		ExpiresAt:       now.Add(inviteLifetime),
		UpdatedAt:       now,
	})
	if err != nil {
		return domain.Invitation{}, err
	}
	if err := s.mailer.SendInvite(ctx, invite); err != nil {
		return domain.Invitation{}, err
	}
	return invite, nil
}

func (s *Service) ResendInvite(ctx context.Context, actor domain.User, inviteID domain.ID) (domain.Invitation, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return domain.Invitation{}, err
	}
	invite, err := s.repository.FindInvitationByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return domain.Invitation{}, ErrInviteInvalid
		}
		return domain.Invitation{}, err
	}
	if invite.Status != domain.InvitationStatusPending {
		return domain.Invitation{}, ErrInviteInvalid
	}
	if inviteExpired(invite, s.clock.Now()) {
		return domain.Invitation{}, ErrInviteExpired
	}
	if err := s.mailer.SendInvite(ctx, invite); err != nil {
		return domain.Invitation{}, err
	}
	return invite, nil
}

func (s *Service) RevokeInvite(ctx context.Context, actor domain.User, inviteID domain.ID) error {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return err
	}
	invite, err := s.repository.FindInvitationByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrInviteInvalid
		}
		return err
	}
	if invite.Status != domain.InvitationStatusPending {
		return ErrInviteInvalid
	}
	now := s.clock.Now()
	invite.Status = domain.InvitationStatusRevoked
	invite.RevokedAt = &now
	invite.UpdatedAt = now
	_, err = s.repository.UpdateInvitation(ctx, invite)
	return err
}

func (s *Service) AcceptInvite(ctx context.Context, token string, input AcceptInviteInput) (domain.User, error) {
	if strings.TrimSpace(token) == "" {
		return domain.User{}, ErrInviteInvalid
	}
	invite, err := s.repository.FindInvitationByTokenHash(ctx, token)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return domain.User{}, ErrInviteInvalid
		}
		return domain.User{}, err
	}
	if invite.Status != domain.InvitationStatusPending {
		return domain.User{}, ErrInviteInvalid
	}
	now := s.clock.Now()
	if inviteExpired(invite, now) {
		return domain.User{}, ErrInviteExpired
	}

	user, err := s.repository.FindUserByEmail(ctx, invite.Email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return domain.User{}, err
	}
	if errors.Is(err, ErrNotFound) {
		user = domain.User{
			Email:     invite.Email,
			Role:      invite.Role,
			Active:    true,
			CreatedAt: now,
		}
	}
	user.Name = input.Name
	user.Company = input.Company
	user.Phone = input.Phone
	user.Notes = input.Notes
	user.Role = invite.Role
	user.Active = true
	user.UpdatedAt = now

	invite.Status = domain.InvitationStatusAccepted
	invite.AcceptedAt = &now
	invite.UpdatedAt = now
	return s.repository.AcceptInvitation(ctx, invite, user)
}

func (s *Service) UpdateUser(ctx context.Context, actor domain.User, id domain.ID, input UpdateUserInput) (domain.User, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return domain.User{}, err
	}
	user, err := s.repository.FindUserByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}

	if input.Email != "" {
		email, err := normalizeValidEmail(input.Email)
		if err != nil {
			return domain.User{}, err
		}
		if email != domain.NormalizeEmail(user.Email) {
			if strings.TrimSpace(user.CognitoSub) != "" {
				return domain.User{}, ErrValidation
			}
			if err := s.ensureEmailAvailable(ctx, email); err != nil {
				return domain.User{}, err
			}
			user.Email = email
		}
	}
	if input.Name != "" {
		user.Name = input.Name
	}
	if input.Company != "" {
		user.Company = input.Company
	}
	if input.Phone != "" {
		user.Phone = input.Phone
	}
	if input.Notes != "" {
		user.Notes = input.Notes
	}
	if input.Role != nil {
		if !validRole(*input.Role) {
			return domain.User{}, ErrValidation
		}
		finalActive := user.Active
		if input.Active != nil {
			finalActive = *input.Active
		}
		if *input.Role == domain.UserRoleSuperAdmin && !finalActive {
			return domain.User{}, ErrForbidden
		}
		if user.Role == domain.UserRoleSuperAdmin && *input.Role != domain.UserRoleSuperAdmin && user.Active {
			if err := s.ensureNotLastActiveSuperAdmin(ctx); err != nil {
				return domain.User{}, err
			}
		}
		user.Role = *input.Role
	}
	if input.Active != nil {
		if user.Active && !*input.Active && user.Role == domain.UserRoleSuperAdmin {
			if err := s.ensureNotLastActiveSuperAdmin(ctx); err != nil {
				return domain.User{}, err
			}
		}
		wasActive := user.Active
		user.Active = *input.Active
		user.UpdatedAt = s.clock.Now()
		user, err = s.repository.UpdateUser(ctx, user)
		if err != nil {
			return domain.User{}, err
		}
		if wasActive && !user.Active {
			if err := s.sessions.RevokeUserSessions(ctx, user.ID); err != nil {
				return domain.User{}, err
			}
		}
		return user, nil
	}

	user.UpdatedAt = s.clock.Now()
	return s.repository.UpdateUser(ctx, user)
}

func (s *Service) UpdateOwnProfile(ctx context.Context, actor domain.User, input UpdateOwnProfileInput) (domain.User, error) {
	if !actor.Active {
		return domain.User{}, ErrForbidden
	}
	user, err := s.repository.FindUserByID(ctx, actor.ID)
	if err != nil {
		return domain.User{}, err
	}
	user.Name = input.Name
	user.Company = input.Company
	user.Phone = input.Phone
	user.Notes = input.Notes
	user.UpdatedAt = s.clock.Now()
	return s.repository.UpdateUser(ctx, user)
}

func (s *Service) DeleteUser(ctx context.Context, actor domain.User, id domain.ID) error {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return err
	}
	user, err := s.repository.FindUserByID(ctx, id)
	if err != nil {
		return err
	}
	if user.Role == domain.UserRoleSuperAdmin && user.Active {
		if err := s.ensureNotLastActiveSuperAdmin(ctx); err != nil {
			return err
		}
	}
	return s.repository.DeleteUser(ctx, id)
}

func requireActiveSuperAdmin(actor domain.User) error {
	if actor.Role != domain.UserRoleSuperAdmin || !actor.Active {
		return ErrForbidden
	}
	return nil
}

func normalizeValidEmail(email string) (string, error) {
	normalized := domain.NormalizeEmail(email)
	if normalized == "" || !strings.Contains(normalized, "@") {
		return "", ErrValidation
	}
	return normalized, nil
}

func normalizeRole(role domain.UserRole) domain.UserRole {
	if role == "" {
		return domain.UserRoleUser
	}
	return role
}

func validRole(role domain.UserRole) bool {
	return role == domain.UserRoleSuperAdmin || role == domain.UserRoleUser
}

func (s *Service) ensureEmailAvailable(ctx context.Context, email string) error {
	if _, err := s.repository.FindUserByEmail(ctx, email); err == nil {
		return ErrDuplicateEmail
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

func (s *Service) ensureNotLastActiveSuperAdmin(ctx context.Context) error {
	count, err := s.repository.CountActiveSuperAdmins(ctx)
	if err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastSuperAdmin
	}
	return nil
}

func inviteExpired(invite domain.Invitation, now time.Time) bool {
	return !now.Before(invite.ExpiresAt)
}

func newInviteTokenHash() (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return hex.EncodeToString(token), nil
}
