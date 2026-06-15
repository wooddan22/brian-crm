//go:build integration

package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func TestUserRepositoryCRUDAndHardDeleteCascade(t *testing.T) {
	repo, pool := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	admin, err := repo.CreateUser(ctx, domain.User{
		Email:     " Admin@Example.COM ",
		Name:      "Admin User",
		Company:   "Example",
		Phone:     "555-0100",
		Notes:     "seed",
		Role:      domain.UserRoleSuperAdmin,
		Active:    true,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if admin.ID == "" || admin.Email != "admin@example.com" {
		t.Fatalf("created admin = %#v, want generated id and normalized email", admin)
	}

	found, err := repo.FindUserByEmail(ctx, "ADMIN@example.com")
	if err != nil {
		t.Fatalf("FindUserByEmail() error = %v", err)
	}
	if found.ID != admin.ID {
		t.Fatalf("FindUserByEmail() id = %q, want %q", found.ID, admin.ID)
	}

	found.Company = "Updated Co"
	found.Phone = "555-0199"
	updated, err := repo.UpdateUser(ctx, found)
	if err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if updated.Company != "Updated Co" || updated.Phone != "555-0199" {
		t.Fatalf("updated user = %#v, want changed profile fields", updated)
	}

	listed, err := repo.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("ListUsers() length = %d, want 1", len(listed))
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO organizations (id, user_id, name, lifecycle_status)
		VALUES ('11111111-1111-4111-8111-111111111111', $1, 'Cascade Co', 'prospect')
	`, admin.ID)
	if err != nil {
		t.Fatalf("seed organization: %v", err)
	}
	secondAdmin := integrationUser("Second Admin", "second@example.com", domain.UserRoleSuperAdmin, true, now)
	if _, err := repo.CreateUser(ctx, secondAdmin); err != nil {
		t.Fatalf("create second admin: %v", err)
	}
	if err := repo.DeleteUser(ctx, admin.ID); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	var orgCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE user_id = $1`, admin.ID).Scan(&orgCount); err != nil {
		t.Fatalf("count organizations: %v", err)
	}
	if orgCount != 0 {
		t.Fatalf("organization count after hard delete = %d, want 0", orgCount)
	}
}

func TestUserRepositoryRejectsDuplicateNormalizedEmails(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	if _, err := repo.CreateUser(ctx, integrationUser("Original", "Mixed@Example.COM", domain.UserRoleUser, true, now)); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	_, err := repo.CreateUser(ctx, integrationUser("Duplicate", " mixed@example.com ", domain.UserRoleUser, true, now))
	if !errors.Is(err, users.ErrDuplicateEmail) {
		t.Fatalf("duplicate error = %v, want %v", err, users.ErrDuplicateEmail)
	}
}

func TestUserRepositoryInvitationDuplicateProtection(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	admin, err := repo.CreateUser(ctx, integrationUser("Admin", "admin@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if _, err := repo.CreateInvitation(ctx, integrationInvite("existing@example.com", "existing-token", admin.ID, now)); err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	_, err = repo.CreateInvitation(ctx, integrationInvite(" Existing@Example.COM ", "duplicate-token", admin.ID, now))
	if !errors.Is(err, users.ErrDuplicateEmail) {
		t.Fatalf("pending invite duplicate error = %v, want %v", err, users.ErrDuplicateEmail)
	}

	if _, err := repo.CreateUser(ctx, integrationUser("Existing User", "user@example.com", domain.UserRoleUser, true, now)); err != nil {
		t.Fatalf("create existing user: %v", err)
	}
	_, err = repo.CreateInvitation(ctx, integrationInvite("USER@example.com", "user-token", admin.ID, now))
	if !errors.Is(err, users.ErrDuplicateEmail) {
		t.Fatalf("existing user invite error = %v, want %v", err, users.ErrDuplicateEmail)
	}
}

func TestUserRepositoryAcceptInvitationIsSingleUse(t *testing.T) {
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

	accepted, err := repo.AcceptInvitation(ctx, invite, domain.User{
		Email:     invite.Email,
		Name:      "Invitee",
		Company:   "Accepted Co",
		Role:      invite.Role,
		Active:    true,
		CreatedAt: now.Add(time.Hour),
		UpdatedAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("AcceptInvitation() error = %v", err)
	}
	if accepted.ID == "" || accepted.Email != "invitee@example.com" || !accepted.Active {
		t.Fatalf("accepted user = %#v, want active invited user", accepted)
	}

	_, err = repo.AcceptInvitation(ctx, invite, accepted)
	if !errors.Is(err, users.ErrInviteInvalid) {
		t.Fatalf("reuse invite error = %v, want %v", err, users.ErrInviteInvalid)
	}
}

func TestUserRepositoryRejectsInvalidInvitations(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	admin, err := repo.CreateUser(ctx, integrationUser("Admin", "admin@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	expired := integrationInvite("expired@example.com", "expired-token", admin.ID, now)
	expired.ExpiresAt = now.Add(-time.Minute)
	expired, err = repo.CreateInvitation(ctx, expired)
	if err != nil {
		t.Fatalf("create expired invite: %v", err)
	}
	_, err = repo.AcceptInvitation(ctx, expired, domain.User{Email: expired.Email, Role: expired.Role, Active: true, UpdatedAt: now})
	if !errors.Is(err, users.ErrInviteExpired) {
		t.Fatalf("expired invite error = %v, want %v", err, users.ErrInviteExpired)
	}

	revoked := integrationInvite("revoked@example.com", "revoked-token", admin.ID, now)
	revoked, err = repo.CreateInvitation(ctx, revoked)
	if err != nil {
		t.Fatalf("create revoked invite: %v", err)
	}
	revoked.Status = domain.InvitationStatusRevoked
	revoked.RevokedAt = &now
	if _, err := repo.UpdateInvitation(ctx, revoked); err != nil {
		t.Fatalf("revoke invite: %v", err)
	}
	_, err = repo.AcceptInvitation(ctx, revoked, domain.User{Email: revoked.Email, Role: revoked.Role, Active: true, UpdatedAt: now})
	if !errors.Is(err, users.ErrInviteInvalid) {
		t.Fatalf("revoked invite error = %v, want %v", err, users.ErrInviteInvalid)
	}
}

func TestUserRepositoryProtectsLastActiveSuperAdmin(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	admin, err := repo.CreateUser(ctx, integrationUser("Admin", "admin@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := repo.DeleteUser(ctx, admin.ID); !errors.Is(err, users.ErrLastSuperAdmin) {
		t.Fatalf("delete last admin error = %v, want %v", err, users.ErrLastSuperAdmin)
	}
	admin.Active = false
	if _, err := repo.UpdateUser(ctx, admin); !errors.Is(err, users.ErrLastSuperAdmin) {
		t.Fatalf("disable last admin error = %v, want %v", err, users.ErrLastSuperAdmin)
	}
	admin.Active = true
	admin.Role = domain.UserRoleUser
	if _, err := repo.UpdateUser(ctx, admin); !errors.Is(err, users.ErrLastSuperAdmin) {
		t.Fatalf("demote last admin error = %v, want %v", err, users.ErrLastSuperAdmin)
	}
}

func TestUserRepositoryConcurrentLastSuperAdminDeletes(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	first, err := repo.CreateUser(ctx, integrationUser("First Admin", "first@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create first admin: %v", err)
	}
	second, err := repo.CreateUser(ctx, integrationUser("Second Admin", "second@example.com", domain.UserRoleSuperAdmin, true, now))
	if err != nil {
		t.Fatalf("create second admin: %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []domain.ID{first.ID, second.ID} {
		wg.Add(1)
		go func(id domain.ID) {
			defer wg.Done()
			<-start
			errs <- repo.DeleteUser(ctx, id)
		}(id)
	}
	close(start)
	wg.Wait()
	close(errs)

	successes := 0
	lastAdminFailures := 0
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, users.ErrLastSuperAdmin):
			lastAdminFailures++
		default:
			t.Fatalf("concurrent delete unexpected error: %v", err)
		}
	}
	if successes != 1 || lastAdminFailures != 1 {
		t.Fatalf("concurrent deletes successes=%d lastAdminFailures=%d, want 1 and 1", successes, lastAdminFailures)
	}
}

func fixedIntegrationTime() time.Time {
	return time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
}

func integrationUser(name, email string, role domain.UserRole, active bool, now time.Time) domain.User {
	return domain.User{
		Email:     email,
		Name:      name,
		Company:   "Example",
		Phone:     "555-0100",
		Notes:     "integration",
		Role:      role,
		Active:    active,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func integrationInvite(email, token string, invitedBy domain.ID, now time.Time) domain.Invitation {
	return domain.Invitation{
		Email:           email,
		Role:            domain.UserRoleUser,
		TokenHash:       token,
		InvitedByUserID: invitedBy,
		Status:          domain.InvitationStatusPending,
		CreatedAt:       now,
		ExpiresAt:       now.Add(7 * 24 * time.Hour),
		UpdatedAt:       now,
	}
}
