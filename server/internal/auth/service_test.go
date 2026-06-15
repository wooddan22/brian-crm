package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func TestServiceAuthenticatesLinkedActiveLocalUser(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	repo.users["user-1"] = domain.User{
		ID:         "user-1",
		Email:      "local@example.com",
		CognitoSub: "sub-1",
		Role:       domain.UserRoleSuperAdmin,
		Active:     true,
	}
	service := NewService(staticValidator{claims: validClaims("sub-1", "cognito@example.com", now)}, repo, "bootstrap@example.com", func() time.Time { return now })

	user, err := service.AuthenticateHuman(ctx, "token")
	if err != nil {
		t.Fatalf("AuthenticateHuman() error = %v", err)
	}
	if user.ID != "user-1" || user.Email != "local@example.com" || user.Role != domain.UserRoleSuperAdmin {
		t.Fatalf("authenticated user = %#v, want local linked user and role", user)
	}
}

func TestServiceDeniesInactiveLinkedUser(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	repo.users["user-1"] = domain.User{ID: "user-1", Email: "local@example.com", CognitoSub: "sub-1", Active: false}
	service := NewService(staticValidator{claims: validClaims("sub-1", "local@example.com", now)}, repo, "", func() time.Time { return now })

	_, err := service.AuthenticateHuman(ctx, "token")
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("AuthenticateHuman() error = %v, want %v", err, ErrUnauthorized)
	}
}

func TestServiceReturnsAccountNotProvisionedForUnlinkedUser(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	service := NewService(staticValidator{claims: validClaims("sub-1", "unlinked@example.com", now)}, repo, "bootstrap@example.com", func() time.Time { return now })

	_, err := service.AuthenticateHuman(ctx, "token")
	if !errors.Is(err, ErrAccountNotProvisioned) {
		t.Fatalf("AuthenticateHuman() error = %v, want %v", err, ErrAccountNotProvisioned)
	}
}

func TestServiceBootstrapsOnlyFirstActiveSuperAdmin(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	service := NewService(staticValidator{claims: validClaims("sub-1", " Admin@Example.COM ", now)}, repo, "admin@example.com", func() time.Time { return now })

	user, err := service.AuthenticateHuman(ctx, "token")
	if err != nil {
		t.Fatalf("first bootstrap AuthenticateHuman() error = %v", err)
	}
	if user.Role != domain.UserRoleSuperAdmin || !user.Active || user.CognitoSub != "sub-1" {
		t.Fatalf("bootstrapped user = %#v, want active linked super admin", user)
	}

	service.validator = staticValidator{claims: validClaims("sub-2", "admin@example.com", now)}
	_, err = service.AuthenticateHuman(ctx, "token")
	if !errors.Is(err, ErrAccountNotProvisioned) {
		t.Fatalf("second bootstrap error = %v, want %v", err, ErrAccountNotProvisioned)
	}
}

func TestServiceAcceptInviteWithCognitoLinksPendingInvite(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	repo.invitations["invite-1"] = domain.Invitation{
		ID:        "invite-1",
		Email:     "invitee@example.com",
		Role:      domain.UserRoleUser,
		TokenHash: "invite-token",
		Status:    domain.InvitationStatusPending,
		CreatedAt: now.Add(-time.Hour),
		ExpiresAt: now.Add(time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	service := NewService(staticValidator{claims: validClaims("cognito-sub-1", " Invitee@Example.COM ", now)}, repo, "", func() time.Time { return now })

	user, err := service.AcceptInviteWithCognito(ctx, "id-token", "invite-token", AcceptInviteInput{
		Name:    "Invitee User",
		Company: "Acme",
		Phone:   "555-0100",
		Notes:   "ready",
	})
	if err != nil {
		t.Fatalf("AcceptInviteWithCognito() error = %v", err)
	}
	if user.CognitoSub != "cognito-sub-1" || user.Email != "invitee@example.com" || !user.Active {
		t.Fatalf("accepted user = %#v, want active linked Cognito user", user)
	}
	if user.Name != "Invitee User" || user.Phone != "555-0100" || user.Company != "Acme" || user.Notes != "ready" {
		t.Fatalf("accepted profile = %#v, want saved local profile fields", user)
	}
	invite := repo.invitations["invite-1"]
	if invite.Status != domain.InvitationStatusAccepted || invite.AcceptedAt == nil || !invite.AcceptedAt.Equal(now) {
		t.Fatalf("invite after accept = %#v, want accepted at %v", invite, now)
	}
}

func TestServiceAcceptInviteWithCognitoRequiresNameAndPhone(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()

	tests := []struct {
		name  string
		input AcceptInviteInput
	}{
		{name: "missing name", input: AcceptInviteInput{Phone: "555-0100"}},
		{name: "missing phone", input: AcceptInviteInput{Name: "Invitee User"}},
		{name: "blank name and phone", input: AcceptInviteInput{Name: " ", Phone: " "}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeAuthRepository()
			repo.invitations["invite-1"] = domain.Invitation{
				ID:        "invite-1",
				Email:     "invitee@example.com",
				Role:      domain.UserRoleUser,
				TokenHash: "invite-token",
				Status:    domain.InvitationStatusPending,
				CreatedAt: now.Add(-time.Hour),
				ExpiresAt: now.Add(time.Hour),
				UpdatedAt: now.Add(-time.Hour),
			}
			service := NewService(staticValidator{claims: validClaims("cognito-sub-1", "invitee@example.com", now)}, repo, "", func() time.Time { return now })

			_, err := service.AcceptInviteWithCognito(ctx, "id-token", "invite-token", tt.input)
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("AcceptInviteWithCognito() error = %v, want %v", err, ErrValidation)
			}
			if repo.invitations["invite-1"].Status != domain.InvitationStatusPending || len(repo.users) != 0 {
				t.Fatalf("invite/users mutated on validation failure: invites=%#v users=%#v", repo.invitations, repo.users)
			}
		})
	}
}

func TestServiceAcceptInviteWithCognitoRejectsEmailMismatch(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	repo.invitations["invite-1"] = domain.Invitation{
		ID:        "invite-1",
		Email:     "invitee@example.com",
		Role:      domain.UserRoleUser,
		TokenHash: "invite-token",
		Status:    domain.InvitationStatusPending,
		CreatedAt: now.Add(-time.Hour),
		ExpiresAt: now.Add(time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	service := NewService(staticValidator{claims: validClaims("cognito-sub-1", "other@example.com", now)}, repo, "", func() time.Time { return now })

	_, err := service.AcceptInviteWithCognito(ctx, "id-token", "invite-token", AcceptInviteInput{Name: "Invitee", Phone: "555-0100"})
	if !errors.Is(err, ErrInviteEmailMismatch) {
		t.Fatalf("AcceptInviteWithCognito() error = %v, want %v", err, ErrInviteEmailMismatch)
	}
	if repo.invitations["invite-1"].Status != domain.InvitationStatusPending || len(repo.users) != 0 {
		t.Fatalf("invite/users mutated on mismatch: invites=%#v users=%#v", repo.invitations, repo.users)
	}
}

func TestServiceAcceptInviteWithCognitoCannotReuseToken(t *testing.T) {
	ctx := context.Background()
	now := fixedAuthTime()
	repo := newFakeAuthRepository()
	repo.invitations["invite-1"] = domain.Invitation{
		ID:        "invite-1",
		Email:     "invitee@example.com",
		Role:      domain.UserRoleUser,
		TokenHash: "invite-token",
		Status:    domain.InvitationStatusPending,
		CreatedAt: now.Add(-time.Hour),
		ExpiresAt: now.Add(time.Hour),
		UpdatedAt: now.Add(-time.Hour),
	}
	service := NewService(staticValidator{claims: validClaims("cognito-sub-1", "invitee@example.com", now)}, repo, "", func() time.Time { return now })

	if _, err := service.AcceptInviteWithCognito(ctx, "id-token", "invite-token", AcceptInviteInput{Name: "Invitee", Phone: "555-0100"}); err != nil {
		t.Fatalf("first AcceptInviteWithCognito() error = %v", err)
	}
	_, err := service.AcceptInviteWithCognito(ctx, "id-token", "invite-token", AcceptInviteInput{Name: "Invitee", Phone: "555-0100"})
	if !errors.Is(err, users.ErrInviteInvalid) {
		t.Fatalf("second AcceptInviteWithCognito() error = %v, want %v", err, users.ErrInviteInvalid)
	}
}

type staticValidator struct {
	claims Claims
	err    error
}

func (s staticValidator) ValidateIDToken(context.Context, string) (Claims, error) {
	return s.claims, s.err
}

type fakeAuthRepository struct {
	users       map[domain.ID]domain.User
	invitations map[domain.ID]domain.Invitation
	nextUserID  int
}

func newFakeAuthRepository() *fakeAuthRepository {
	return &fakeAuthRepository{
		users:       map[domain.ID]domain.User{},
		invitations: map[domain.ID]domain.Invitation{},
		nextUserID:  1,
	}
}

func (f *fakeAuthRepository) FindUserByCognitoSub(_ context.Context, sub string) (domain.User, error) {
	for _, user := range f.users {
		if user.CognitoSub == sub {
			return user, nil
		}
	}
	return domain.User{}, ErrAccountNotProvisioned
}

func (f *fakeAuthRepository) FindUserByEmail(_ context.Context, email string) (domain.User, error) {
	normalized := domain.NormalizeEmail(email)
	for _, user := range f.users {
		if domain.NormalizeEmail(user.Email) == normalized {
			return user, nil
		}
	}
	return domain.User{}, ErrAccountNotProvisioned
}

func (f *fakeAuthRepository) FindInvitationByTokenHash(_ context.Context, tokenHash string) (domain.Invitation, error) {
	for _, invite := range f.invitations {
		if invite.TokenHash == tokenHash {
			return invite, nil
		}
	}
	return domain.Invitation{}, users.ErrNotFound
}

func (f *fakeAuthRepository) AcceptInvitationWithCognito(_ context.Context, invite domain.Invitation, user domain.User) (domain.User, error) {
	current, ok := f.invitations[invite.ID]
	if !ok || current.TokenHash != invite.TokenHash || current.Status != domain.InvitationStatusPending {
		return domain.User{}, users.ErrInviteInvalid
	}
	current.Status = domain.InvitationStatusAccepted
	current.AcceptedAt = invite.AcceptedAt
	current.UpdatedAt = invite.UpdatedAt
	f.invitations[current.ID] = current

	for id, existing := range f.users {
		if domain.NormalizeEmail(existing.Email) == domain.NormalizeEmail(current.Email) {
			user.ID = id
			user.Email = current.Email
			user.Role = current.Role
			user.Active = true
			f.users[id] = user
			return user, nil
		}
	}
	if user.ID == "" {
		user.ID = domain.ID("generated-user-" + string(rune('0'+f.nextUserID)))
		f.nextUserID++
	}
	user.Email = current.Email
	user.Role = current.Role
	user.Active = true
	f.users[user.ID] = user
	return user, nil
}

func (f *fakeAuthRepository) CountActiveSuperAdmins(context.Context) (int, error) {
	count := 0
	for _, user := range f.users {
		if user.Role == domain.UserRoleSuperAdmin && user.Active {
			count++
		}
	}
	return count, nil
}

func (f *fakeAuthRepository) BootstrapSuperAdminIfNone(_ context.Context, claims Claims, now time.Time) (domain.User, error) {
	count, err := f.CountActiveSuperAdmins(context.Background())
	if err != nil {
		return domain.User{}, err
	}
	if count > 0 {
		return domain.User{}, ErrAccountNotProvisioned
	}
	email := domain.NormalizeEmail(claims.Email)
	for id, user := range f.users {
		if domain.NormalizeEmail(user.Email) == email {
			user.CognitoSub = claims.Subject
			user.Role = domain.UserRoleSuperAdmin
			user.Active = true
			user.UpdatedAt = now
			f.users[id] = user
			return user, nil
		}
	}
	user := domain.User{
		ID:         domain.ID("generated-user"),
		Email:      email,
		CognitoSub: claims.Subject,
		Role:       domain.UserRoleSuperAdmin,
		Active:     true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	f.users[user.ID] = user
	return user, nil
}

func validClaims(sub, email string, now time.Time) Claims {
	return Claims{
		Subject:       sub,
		Email:         email,
		EmailVerified: true,
		TokenUse:      "id",
		Issuer:        "https://issuer.example",
		Audience:      "client-id",
		ExpiresAt:     now.Add(time.Hour),
	}
}

func fixedAuthTime() time.Time {
	return time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
}
