package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
)

func TestServiceListUsersRequiresActiveSuperAdmin(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	normal := activeUser("user-1")
	repo.users[admin.ID] = admin
	repo.users[normal.ID] = normal
	service := newTestService(repo, fixedTime())

	users, err := service.ListUsers(ctx, admin)
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("got %d users, want 2", len(users))
	}

	_, err = service.ListUsers(ctx, normal)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("normal user error = %v, want %v", err, ErrForbidden)
	}

	inactiveAdmin := admin
	inactiveAdmin.Active = false
	_, err = service.ListUsers(ctx, inactiveAdmin)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("inactive admin error = %v, want %v", err, ErrForbidden)
	}
}

func TestServiceCreateUserRejectsDuplicateNormalizedEmail(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	repo.users[admin.ID] = admin
	service := newTestService(repo, fixedTime())

	created, err := service.CreateUser(ctx, admin, CreateUserInput{
		Email:   " New@Example.COM ",
		Name:    "New User",
		Company: "Example",
		Role:    domain.UserRoleUser,
		Active:  true,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if created.Email != "new@example.com" {
		t.Fatalf("created email = %q, want normalized email", created.Email)
	}

	_, err = service.CreateUser(ctx, admin, CreateUserInput{
		Email:  "new@example.com",
		Name:   "Duplicate User",
		Role:   domain.UserRoleUser,
		Active: true,
	})
	if !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("duplicate error = %v, want %v", err, ErrDuplicateEmail)
	}

	_, err = service.CreateUser(ctx, activeUser("user-1"), CreateUserInput{
		Email:  "other@example.com",
		Name:   "Other User",
		Role:   domain.UserRoleUser,
		Active: true,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("normal user error = %v, want %v", err, ErrForbidden)
	}
}

func TestServiceInviteResendRevokeAndAcceptLifecycle(t *testing.T) {
	ctx := context.Background()
	now := fixedTime()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	repo.users[admin.ID] = admin
	mailer := &recordingMailer{}
	service := NewService(repo, mailer, &recordingSessionManager{}, fakeClock{now: now})

	invite, err := service.InviteUser(ctx, admin, InviteUserInput{
		Email: " Invited@Example.COM ",
		Role:  domain.UserRoleUser,
	})
	if err != nil {
		t.Fatalf("InviteUser() error = %v", err)
	}
	if invite.Email != "invited@example.com" {
		t.Fatalf("invite email = %q, want normalized email", invite.Email)
	}
	if invite.ExpiresAt != now.Add(7*24*time.Hour) {
		t.Fatalf("expires at = %v, want %v", invite.ExpiresAt, now.Add(7*24*time.Hour))
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("mailer calls = %d, want 1", len(mailer.sent))
	}

	_, err = service.InviteUser(ctx, admin, InviteUserInput{
		Email: "invited@example.com",
		Role:  domain.UserRoleUser,
	})
	if !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("pending invite duplicate error = %v, want %v", err, ErrDuplicateEmail)
	}

	resent, err := service.ResendInvite(ctx, admin, invite.ID)
	if err != nil {
		t.Fatalf("ResendInvite() error = %v", err)
	}
	if resent.ID != invite.ID {
		t.Fatalf("resent invite id = %q, want %q", resent.ID, invite.ID)
	}
	if len(mailer.sent) != 2 {
		t.Fatalf("mailer calls after resend = %d, want 2", len(mailer.sent))
	}

	if err := service.RevokeInvite(ctx, admin, invite.ID); err != nil {
		t.Fatalf("RevokeInvite() error = %v", err)
	}
	_, err = service.AcceptInvite(ctx, invite.TokenHash, AcceptInviteInput{Name: "Invited User"})
	if !errors.Is(err, ErrInviteInvalid) {
		t.Fatalf("accept revoked invite error = %v, want %v", err, ErrInviteInvalid)
	}
}

func TestServiceInviteExpiryBoundaryAndSingleUseAcceptance(t *testing.T) {
	ctx := context.Background()
	now := fixedTime()
	expiresAt := now.Add(7 * 24 * time.Hour)

	t.Run("valid before expiry", func(t *testing.T) {
		repo := newFakeRepository()
		admin := activeAdmin("admin-1")
		repo.users[admin.ID] = admin
		service := newTestService(repo, now)
		invite, err := service.InviteUser(ctx, admin, InviteUserInput{
			Email: "before@example.com",
			Role:  domain.UserRoleUser,
		})
		if err != nil {
			t.Fatalf("InviteUser() error = %v", err)
		}

		service.clock = fakeClock{now: expiresAt.Add(-time.Nanosecond)}
		created, err := service.AcceptInvite(ctx, invite.TokenHash, AcceptInviteInput{
			Name:    "Before Boundary",
			Company: "Example",
			Phone:   "555-0100",
			Notes:   "accepted",
		})
		if err != nil {
			t.Fatalf("AcceptInvite() error = %v", err)
		}
		if !created.Active || created.Email != "before@example.com" {
			t.Fatalf("accepted user = %#v, want active normalized invited user", created)
		}

		_, err = service.AcceptInvite(ctx, invite.TokenHash, AcceptInviteInput{Name: "Second Try"})
		if !errors.Is(err, ErrInviteInvalid) {
			t.Fatalf("second accept error = %v, want %v", err, ErrInviteInvalid)
		}
	})

	t.Run("invalid at expiry", func(t *testing.T) {
		repo := newFakeRepository()
		admin := activeAdmin("admin-1")
		repo.users[admin.ID] = admin
		service := newTestService(repo, now)
		invite, err := service.InviteUser(ctx, admin, InviteUserInput{
			Email: "at-boundary@example.com",
			Role:  domain.UserRoleUser,
		})
		if err != nil {
			t.Fatalf("InviteUser() error = %v", err)
		}

		service.clock = fakeClock{now: expiresAt}
		_, err = service.AcceptInvite(ctx, invite.TokenHash, AcceptInviteInput{Name: "At Boundary"})
		if !errors.Is(err, ErrInviteExpired) {
			t.Fatalf("accept at expiry error = %v, want %v", err, ErrInviteExpired)
		}
	})
}

func TestServiceUpdateUserAndOwnProfileRules(t *testing.T) {
	ctx := context.Background()
	now := fixedTime()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	user := activeUser("user-1")
	repo.users[admin.ID] = admin
	repo.users[user.ID] = user
	sessions := &recordingSessionManager{}
	service := NewService(repo, &recordingMailer{}, sessions, fakeClock{now: now})

	superAdminRole := domain.UserRoleSuperAdmin
	updated, err := service.UpdateUser(ctx, admin, user.ID, UpdateUserInput{
		Name:    "Promoted User",
		Company: "Promoted Co",
		Phone:   "555-0199",
		Notes:   "promoted",
		Role:    &superAdminRole,
	})
	if err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if updated.Role != domain.UserRoleSuperAdmin || updated.Name != "Promoted User" {
		t.Fatalf("updated user = %#v, want promoted profile update", updated)
	}

	inactive := updated
	inactive.Active = false
	repo.users[inactive.ID] = inactive
	_, err = service.UpdateUser(ctx, admin, inactive.ID, UpdateUserInput{Role: &superAdminRole})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("promote inactive error = %v, want %v", err, ErrForbidden)
	}

	repo.users[user.ID] = user
	falseValue := false
	disabled, err := service.UpdateUser(ctx, admin, user.ID, UpdateUserInput{Active: &falseValue})
	if err != nil {
		t.Fatalf("disable user error = %v", err)
	}
	if disabled.Active {
		t.Fatal("disabled user is still active")
	}
	if len(sessions.revoked) != 1 || sessions.revoked[0] != user.ID {
		t.Fatalf("revoked sessions = %#v, want [%q]", sessions.revoked, user.ID)
	}

	repo.users[user.ID] = user
	selfUpdated, err := service.UpdateOwnProfile(ctx, user, UpdateOwnProfileInput{
		Name:    "Self Updated",
		Company: "Self Co",
		Phone:   "555-0111",
		Notes:   "self notes",
	})
	if err != nil {
		t.Fatalf("UpdateOwnProfile() error = %v", err)
	}
	if selfUpdated.Name != "Self Updated" || selfUpdated.Role != domain.UserRoleUser || !selfUpdated.Active {
		t.Fatalf("self updated user = %#v, want profile-only update", selfUpdated)
	}

	_, err = service.UpdateUser(ctx, user, admin.ID, UpdateUserInput{Name: "Nope"})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("normal user update-other error = %v, want %v", err, ErrForbidden)
	}
}

func TestServiceRejectsEmailChangeForLinkedUser(t *testing.T) {
	ctx := context.Background()
	now := fixedTime()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	user := activeUser("user-1")
	user.CognitoSub = "cognito-sub-1"
	repo.users[admin.ID] = admin
	repo.users[user.ID] = user
	service := NewService(repo, &recordingMailer{}, &recordingSessionManager{}, fakeClock{now: now})

	_, err := service.UpdateUser(ctx, admin, user.ID, UpdateUserInput{Email: "changed@example.com"})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("UpdateUser() error = %v, want %v", err, ErrValidation)
	}
	if repo.users[user.ID].Email != user.Email {
		t.Fatalf("linked user email changed to %q, want %q", repo.users[user.ID].Email, user.Email)
	}

	updated, err := service.UpdateUser(ctx, admin, user.ID, UpdateUserInput{Name: "Linked User"})
	if err != nil {
		t.Fatalf("profile-only UpdateUser() error = %v", err)
	}
	if updated.Name != "Linked User" || updated.Email != user.Email {
		t.Fatalf("profile-only update = %#v, want name changed and email preserved", updated)
	}
}

func TestServiceNormalUserManagementActionsAreDenied(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	user := activeUser("user-1")
	repo.users[admin.ID] = admin
	repo.users[user.ID] = user
	service := newTestService(repo, fixedTime())

	_, err := service.InviteUser(ctx, user, InviteUserInput{Email: "invite@example.com", Role: domain.UserRoleUser})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("InviteUser error = %v, want %v", err, ErrForbidden)
	}

	activeFalse := false
	_, err = service.UpdateUser(ctx, user, admin.ID, UpdateUserInput{Active: &activeFalse})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("disable other error = %v, want %v", err, ErrForbidden)
	}

	superAdminRole := domain.UserRoleSuperAdmin
	_, err = service.UpdateUser(ctx, user, user.ID, UpdateUserInput{Role: &superAdminRole})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("promote error = %v, want %v", err, ErrForbidden)
	}

	err = service.DeleteUser(ctx, user, admin.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("DeleteUser error = %v, want %v", err, ErrForbidden)
	}
}

func TestServiceProtectsLastActiveSuperAdmin(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepository()
	admin := activeAdmin("admin-1")
	user := activeUser("user-1")
	repo.users[admin.ID] = admin
	repo.users[user.ID] = user
	service := newTestService(repo, fixedTime())

	falseValue := false
	_, err := service.UpdateUser(ctx, admin, admin.ID, UpdateUserInput{Active: &falseValue})
	if !errors.Is(err, ErrLastSuperAdmin) {
		t.Fatalf("disable last admin error = %v, want %v", err, ErrLastSuperAdmin)
	}

	userRole := domain.UserRoleUser
	_, err = service.UpdateUser(ctx, admin, admin.ID, UpdateUserInput{Role: &userRole})
	if !errors.Is(err, ErrLastSuperAdmin) {
		t.Fatalf("demote last admin error = %v, want %v", err, ErrLastSuperAdmin)
	}

	err = service.DeleteUser(ctx, admin, admin.ID)
	if !errors.Is(err, ErrLastSuperAdmin) {
		t.Fatalf("delete last admin error = %v, want %v", err, ErrLastSuperAdmin)
	}
}

type fakeRepository struct {
	users        map[domain.ID]domain.User
	invitations  map[domain.ID]domain.Invitation
	nextUserID   int
	nextInviteID int
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		users:        map[domain.ID]domain.User{},
		invitations:  map[domain.ID]domain.Invitation{},
		nextUserID:   1,
		nextInviteID: 1,
	}
}

func (f *fakeRepository) ListUsers(context.Context) ([]domain.User, error) {
	users := make([]domain.User, 0, len(f.users))
	for _, user := range f.users {
		users = append(users, user)
	}
	return users, nil
}

func (f *fakeRepository) CreateUser(_ context.Context, user domain.User) (domain.User, error) {
	if user.ID == "" {
		user.ID = domain.ID("generated-user-" + string(rune('0'+f.nextUserID)))
		f.nextUserID++
	}
	f.users[user.ID] = user
	return user, nil
}

func (f *fakeRepository) FindUserByID(_ context.Context, id domain.ID) (domain.User, error) {
	user, ok := f.users[id]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	return user, nil
}

func (f *fakeRepository) FindUserByEmail(_ context.Context, email string) (domain.User, error) {
	normalized := domain.NormalizeEmail(email)
	for _, user := range f.users {
		if domain.NormalizeEmail(user.Email) == normalized {
			return user, nil
		}
	}
	return domain.User{}, ErrNotFound
}

func (f *fakeRepository) UpdateUser(_ context.Context, user domain.User) (domain.User, error) {
	if _, ok := f.users[user.ID]; !ok {
		return domain.User{}, ErrNotFound
	}
	f.users[user.ID] = user
	return user, nil
}

func (f *fakeRepository) DeleteUser(_ context.Context, id domain.ID) error {
	if _, ok := f.users[id]; !ok {
		return ErrNotFound
	}
	delete(f.users, id)
	return nil
}

func (f *fakeRepository) CountActiveSuperAdmins(context.Context) (int, error) {
	count := 0
	for _, user := range f.users {
		if user.Role == domain.UserRoleSuperAdmin && user.Active {
			count++
		}
	}
	return count, nil
}

func (f *fakeRepository) CreateInvitation(_ context.Context, invite domain.Invitation) (domain.Invitation, error) {
	if invite.ID == "" {
		invite.ID = domain.ID("generated-invite-" + string(rune('0'+f.nextInviteID)))
		f.nextInviteID++
	}
	f.invitations[invite.ID] = invite
	return invite, nil
}

func (f *fakeRepository) FindInvitationByID(_ context.Context, id domain.ID) (domain.Invitation, error) {
	invite, ok := f.invitations[id]
	if !ok {
		return domain.Invitation{}, ErrNotFound
	}
	return invite, nil
}

func (f *fakeRepository) FindInvitationByTokenHash(_ context.Context, tokenHash string) (domain.Invitation, error) {
	for _, invite := range f.invitations {
		if invite.TokenHash == tokenHash {
			return invite, nil
		}
	}
	return domain.Invitation{}, ErrNotFound
}

func (f *fakeRepository) FindPendingInvitationByEmail(_ context.Context, email string) (domain.Invitation, error) {
	normalized := domain.NormalizeEmail(email)
	for _, invite := range f.invitations {
		if invite.Email == normalized && invite.Status == domain.InvitationStatusPending {
			return invite, nil
		}
	}
	return domain.Invitation{}, ErrNotFound
}

func (f *fakeRepository) UpdateInvitation(_ context.Context, invite domain.Invitation) (domain.Invitation, error) {
	if _, ok := f.invitations[invite.ID]; !ok {
		return domain.Invitation{}, ErrNotFound
	}
	f.invitations[invite.ID] = invite
	return invite, nil
}

func (f *fakeRepository) AcceptInvitation(_ context.Context, invite domain.Invitation, user domain.User) (domain.User, error) {
	current, ok := f.invitations[invite.ID]
	if !ok {
		return domain.User{}, ErrInviteInvalid
	}
	if current.TokenHash != invite.TokenHash || current.Status != domain.InvitationStatusPending {
		return domain.User{}, ErrInviteInvalid
	}
	if invite.AcceptedAt != nil {
		current.AcceptedAt = invite.AcceptedAt
	}
	current.Status = domain.InvitationStatusAccepted
	current.UpdatedAt = invite.UpdatedAt
	f.invitations[invite.ID] = current

	existing, err := f.FindUserByEmail(context.Background(), current.Email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return domain.User{}, err
	}
	user.Email = current.Email
	user.Role = current.Role
	user.Active = true
	if errors.Is(err, ErrNotFound) {
		return f.CreateUser(context.Background(), user)
	}
	user.ID = existing.ID
	return f.UpdateUser(context.Background(), user)
}

type recordingMailer struct {
	sent []domain.Invitation
}

func (r *recordingMailer) SendInvite(_ context.Context, invite domain.Invitation) error {
	r.sent = append(r.sent, invite)
	return nil
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}

type recordingSessionManager struct {
	revoked []domain.ID
}

func (r *recordingSessionManager) RevokeUserSessions(_ context.Context, userID domain.ID) error {
	r.revoked = append(r.revoked, userID)
	return nil
}

func newTestService(repo *fakeRepository, now time.Time) *Service {
	return NewService(repo, &recordingMailer{}, &recordingSessionManager{}, fakeClock{now: now})
}

func fixedTime() time.Time {
	return time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
}

func activeAdmin(id domain.ID) domain.User {
	return domain.User{
		ID:     id,
		Email:  string(id) + "@example.com",
		Name:   "Admin " + string(id),
		Role:   domain.UserRoleSuperAdmin,
		Active: true,
	}
}

func activeUser(id domain.ID) domain.User {
	return domain.User{
		ID:     id,
		Email:  string(id) + "@example.com",
		Name:   "User " + string(id),
		Role:   domain.UserRoleUser,
		Active: true,
	}
}
