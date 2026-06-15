//go:build integration

package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func TestAuthRepositoryCognitoSubUniqueness(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	first := integrationUser("First", "first@example.com", domain.UserRoleUser, true, now)
	first.CognitoSub = "same-sub"
	if _, err := repo.CreateUser(ctx, first); err != nil {
		t.Fatalf("CreateUser(first) error = %v", err)
	}
	second := integrationUser("Second", "second@example.com", domain.UserRoleUser, true, now)
	second.CognitoSub = "same-sub"
	if _, err := repo.CreateUser(ctx, second); !errors.Is(err, users.ErrValidation) {
		t.Fatalf("CreateUser(duplicate cognito_sub) error = %v, want %v", err, users.ErrValidation)
	}
}

func TestAuthRepositoryBootstrapRaceSafety(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, claims := range []auth.Claims{
		{Subject: "sub-1", Email: "admin@example.com", EmailVerified: true},
		{Subject: "sub-2", Email: "admin@example.com", EmailVerified: true},
	} {
		wg.Add(1)
		go func(claims auth.Claims) {
			defer wg.Done()
			<-start
			_, err := repo.BootstrapSuperAdminIfNone(ctx, claims, now)
			errs <- err
		}(claims)
	}
	close(start)
	wg.Wait()
	close(errs)

	successes := 0
	closed := 0
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, auth.ErrAccountNotProvisioned):
			closed++
		default:
			t.Fatalf("bootstrap unexpected error: %v", err)
		}
	}
	if successes != 1 || closed != 1 {
		t.Fatalf("bootstrap successes=%d closed=%d, want 1 and 1", successes, closed)
	}
	count, err := repo.CountActiveSuperAdmins(ctx)
	if err != nil {
		t.Fatalf("CountActiveSuperAdmins() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("active super admin count = %d, want 1", count)
	}
}

func TestAuthRepositoryAcceptInvitationWithCognitoLinksUserAndIsSingleUse(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	admin, err := repo.CreateUser(ctx, integrationUser("Admin", "admin@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	invite, err := repo.CreateInvitation(ctx, integrationInvite("invitee@example.com", "accept-token", admin.ID, now))
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	acceptedAt := now.Add(time.Hour)
	invite.AcceptedAt = &acceptedAt
	invite.UpdatedAt = acceptedAt

	accepted, err := repo.AcceptInvitationWithCognito(ctx, invite, domain.User{
		Email:      invite.Email,
		CognitoSub: "cognito-sub-1",
		Name:       "Invitee",
		Company:    "Accepted Co",
		Phone:      "555-0100",
		Notes:      "accepted",
		Role:       invite.Role,
		Active:     true,
		CreatedAt:  acceptedAt,
		UpdatedAt:  acceptedAt,
	})
	if err != nil {
		t.Fatalf("AcceptInvitationWithCognito() error = %v", err)
	}
	if accepted.ID == "" || accepted.CognitoSub != "cognito-sub-1" || accepted.Email != "invitee@example.com" || !accepted.Active {
		t.Fatalf("accepted user = %#v, want active Cognito-linked invited user", accepted)
	}
	if accepted.Name != "Invitee" || accepted.Phone != "555-0100" || accepted.Company != "Accepted Co" || accepted.Notes != "accepted" {
		t.Fatalf("accepted user profile = %#v, want saved profile fields", accepted)
	}
	storedInvite, err := repo.FindInvitationByTokenHash(ctx, "accept-token")
	if err != nil {
		t.Fatalf("FindInvitationByTokenHash() error = %v", err)
	}
	if storedInvite.Status != domain.InvitationStatusAccepted || storedInvite.AcceptedAt == nil || !storedInvite.AcceptedAt.Equal(acceptedAt) {
		t.Fatalf("stored invite = %#v, want accepted at %v", storedInvite, acceptedAt)
	}

	_, err = repo.AcceptInvitationWithCognito(ctx, invite, accepted)
	if !errors.Is(err, users.ErrInviteInvalid) {
		t.Fatalf("reuse invite error = %v, want %v", err, users.ErrInviteInvalid)
	}
}
