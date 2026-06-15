package domain

import (
	"testing"
	"time"
)

func TestOrganizationLifecycleStatuses(t *testing.T) {
	want := []OrganizationLifecycleStatus{
		OrganizationLifecycleProspect,
		OrganizationLifecycleCustomer,
		OrganizationLifecycleLost,
	}

	if len(OrganizationLifecycleStatuses) != len(want) {
		t.Fatalf("got %d statuses, want %d", len(OrganizationLifecycleStatuses), len(want))
	}

	for i, status := range want {
		if OrganizationLifecycleStatuses[i] != status {
			t.Fatalf("status %d = %q, want %q", i, OrganizationLifecycleStatuses[i], status)
		}
	}
}

func TestUserRoles(t *testing.T) {
	want := []UserRole{UserRoleSuperAdmin, UserRoleUser}

	if len(UserRoles) != len(want) {
		t.Fatalf("got %d roles, want %d", len(UserRoles), len(want))
	}

	for i, role := range want {
		if UserRoles[i] != role {
			t.Fatalf("role %d = %q, want %q", i, UserRoles[i], role)
		}
	}

	if UserRoleSuperAdmin != "super_admin" {
		t.Fatalf("UserRoleSuperAdmin = %q, want %q", UserRoleSuperAdmin, "super_admin")
	}

	if UserRoleUser != "user" {
		t.Fatalf("UserRoleUser = %q, want %q", UserRoleUser, "user")
	}
}

func TestNormalizeEmail(t *testing.T) {
	got := NormalizeEmail(" ADMIN@Example.COM ")
	if got != "admin@example.com" {
		t.Fatalf("NormalizeEmail() = %q, want %q", got, "admin@example.com")
	}
}

func TestUserManagementDomainFields(t *testing.T) {
	user := User{
		ID:        "user-1",
		Email:     "admin@example.com",
		Name:      "Ada Admin",
		Company:   "Example Co",
		Phone:     "555-0100",
		Notes:     "Primary account owner",
		Role:      UserRoleSuperAdmin,
		Active:    true,
		CreatedAt: mustTestTime(t),
		UpdatedAt: mustTestTime(t),
	}

	if user.Name == "" || user.Company == "" || user.Phone == "" || user.Notes == "" {
		t.Fatalf("user profile fields should be available: %#v", user)
	}

	if user.Role != UserRoleSuperAdmin {
		t.Fatalf("user role = %q, want %q", user.Role, UserRoleSuperAdmin)
	}

	if !user.Active {
		t.Fatal("user active flag should be available")
	}
}

func TestInvitationDomainFields(t *testing.T) {
	acceptedAt := mustTestTime(t)
	revokedAt := mustTestTime(t)
	invite := Invitation{
		ID:              "invite-1",
		Email:           "invited@example.com",
		Role:            UserRoleUser,
		TokenHash:       "hashed-token",
		InvitedByUserID: "user-1",
		Status:          InvitationStatusPending,
		CreatedAt:       mustTestTime(t),
		ExpiresAt:       mustTestTime(t),
		AcceptedAt:      &acceptedAt,
		RevokedAt:       &revokedAt,
		UpdatedAt:       mustTestTime(t),
	}

	if invite.TokenHash == "" || invite.InvitedByUserID == "" {
		t.Fatalf("invitation token and inviter fields should be available: %#v", invite)
	}

	if invite.Status != InvitationStatusPending {
		t.Fatalf("invitation status = %q, want %q", invite.Status, InvitationStatusPending)
	}

	if invite.AcceptedAt == nil || invite.RevokedAt == nil {
		t.Fatal("invitation lifecycle timestamps should be available")
	}
}

func TestInvitationStatuses(t *testing.T) {
	want := []InvitationStatus{
		InvitationStatusPending,
		InvitationStatusAccepted,
		InvitationStatusRevoked,
	}

	if len(InvitationStatuses) != len(want) {
		t.Fatalf("got %d invitation statuses, want %d", len(InvitationStatuses), len(want))
	}

	for i, status := range want {
		if InvitationStatuses[i] != status {
			t.Fatalf("invitation status %d = %q, want %q", i, InvitationStatuses[i], status)
		}
	}
}

func mustTestTime(t *testing.T) time.Time {
	t.Helper()
	return time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
}
