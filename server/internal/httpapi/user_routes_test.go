package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func TestExistingRoutesRemainFunctionalWithDependencies(t *testing.T) {
	router := NewRouter(Dependencies{})

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{name: "health", method: http.MethodGet, path: "/healthz", status: http.StatusOK},
		{name: "schema", method: http.MethodGet, path: "/schema/domain-summary", status: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := perform(router, tt.method, tt.path, tt.body)
			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tt.status, response.Body.String())
			}
		})
	}
}

func TestUserManagementRoutesDelegateAndEncodeJSON(t *testing.T) {
	now := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)
	superAdmin := domain.User{ID: "admin-1", Email: "admin@example.com", Name: "Admin", Role: domain.UserRoleSuperAdmin, Active: true}
	normalUser := domain.User{ID: "user-1", Email: "user@example.com", Name: "User", Company: "Acme", Phone: "555", Notes: "note", Role: domain.UserRoleUser, Active: true}
	invite := domain.Invitation{ID: "invite-1", Email: "new@example.com", Role: domain.UserRoleUser, Status: domain.InvitationStatusPending, TokenHash: "secret-hash", ExpiresAt: now.Add(7 * 24 * time.Hour)}

	auth := &fakeAuth{actor: superAdmin}
	service := &fakeUserService{
		listUsersResult:    []domain.User{superAdmin, normalUser},
		createUserResult:   normalUser,
		inviteResult:       invite,
		resendInviteResult: invite,
		updateUserResult:   normalUser,
		updateOwnResult:    normalUser,
	}
	inviteAuth := &fakeInviteAuthService{acceptInviteResult: normalUser}
	router := NewRouter(Dependencies{UserService: service, Auth: auth, InviteAuthService: inviteAuth})

	listResponse := perform(router, http.MethodGet, "/api/users", "")
	assertStatus(t, listResponse, http.StatusOK)
	assertJSONPath(t, listResponse, "users.0.email", "admin@example.com")
	assertJSONPath(t, listResponse, "users.1.role", "user")
	assertJSONPath(t, listResponse, "users.1.active", true)
	if service.listActor.ID != superAdmin.ID {
		t.Fatalf("ListUsers actor ID = %q, want %q", service.listActor.ID, superAdmin.ID)
	}

	createResponse := perform(router, http.MethodPost, "/api/users", `{"email":"new@example.com","name":"New User","company":"Acme","phone":"123","notes":"hello","role":"user","active":true}`)
	assertStatus(t, createResponse, http.StatusCreated)
	assertJSONPath(t, createResponse, "user.email", "user@example.com")
	if service.createInput.Email != "new@example.com" || service.createInput.Role != domain.UserRoleUser || !service.createInput.Active {
		t.Fatalf("CreateUser input = %+v", service.createInput)
	}

	inviteResponse := perform(router, http.MethodPost, "/api/users/invitations", `{"email":"new@example.com","role":"user"}`)
	assertStatus(t, inviteResponse, http.StatusCreated)
	assertJSONPath(t, inviteResponse, "invitation.email", "new@example.com")
	if bodyHasKey(t, inviteResponse, "token_hash") {
		t.Fatal("invite response exposed token_hash")
	}
	if service.inviteInput.Email != "new@example.com" || service.inviteInput.Role != domain.UserRoleUser {
		t.Fatalf("InviteUser input = %+v", service.inviteInput)
	}

	resendResponse := perform(router, http.MethodPost, "/api/users/invitations/invite-1:resend", "")
	assertStatus(t, resendResponse, http.StatusOK)
	assertJSONPath(t, resendResponse, "invitation.id", "invite-1")
	if service.resendInviteID != "invite-1" {
		t.Fatalf("ResendInvite id = %q", service.resendInviteID)
	}

	revokeResponse := perform(router, http.MethodPost, "/api/users/invitations/invite-1:revoke", "")
	assertStatus(t, revokeResponse, http.StatusNoContent)
	if service.revokeInviteID != "invite-1" {
		t.Fatalf("RevokeInvite id = %q", service.revokeInviteID)
	}

	acceptResponse := performWithHeader(router, http.MethodPost, "/api/users/invitations:accept", `{"token":"invite-token","name":"Accepted","company":"Acme","phone":"555","notes":"ready"}`, "Authorization", "Bearer id-token")
	assertStatus(t, acceptResponse, http.StatusOK)
	assertJSONPath(t, acceptResponse, "user.email", "user@example.com")
	if inviteAuth.rawToken != "id-token" || inviteAuth.inviteToken != "invite-token" || inviteAuth.input.Name != "Accepted" {
		t.Fatalf("AcceptInviteWithCognito raw=%q token=%q input=%+v", inviteAuth.rawToken, inviteAuth.inviteToken, inviteAuth.input)
	}

	updateResponse := perform(router, http.MethodPatch, "/api/users/user-1", `{"email":"changed@example.com","name":"Changed","company":"NewCo","phone":"999","notes":"updated","role":"super_admin","active":false}`)
	assertStatus(t, updateResponse, http.StatusOK)
	assertJSONPath(t, updateResponse, "user.name", "User")
	if service.updateUserID != "user-1" || service.updateInput.Role == nil || *service.updateInput.Role != domain.UserRoleSuperAdmin || service.updateInput.Active == nil || *service.updateInput.Active {
		t.Fatalf("UpdateUser id=%q input=%+v", service.updateUserID, service.updateInput)
	}

	meResponse := perform(router, http.MethodGet, "/api/me", "")
	assertStatus(t, meResponse, http.StatusOK)
	assertJSONPath(t, meResponse, "user.email", "admin@example.com")

	updateMeResponse := perform(router, http.MethodPatch, "/api/me", `{"name":"Self","company":"OwnCo","phone":"111","notes":"self notes"}`)
	assertStatus(t, updateMeResponse, http.StatusOK)
	if service.updateOwnInput.Name != "Self" || service.updateOwnInput.Company != "OwnCo" {
		t.Fatalf("UpdateOwnProfile input = %+v", service.updateOwnInput)
	}

	deleteResponse := perform(router, http.MethodDelete, "/api/users/user-1", "")
	assertStatus(t, deleteResponse, http.StatusNoContent)
	if service.deleteUserID != "user-1" {
		t.Fatalf("DeleteUser id = %q", service.deleteUserID)
	}
}

func TestAcceptInviteRequiresBearerAuth(t *testing.T) {
	inviteAuth := &fakeInviteAuthService{}
	router := NewRouter(Dependencies{InviteAuthService: inviteAuth})

	response := perform(router, http.MethodPost, "/api/users/invitations:accept", `{"token":"invite-token","name":"Accepted","phone":"555"}`)
	assertStatus(t, response, http.StatusUnauthorized)
	if inviteAuth.calls != 0 {
		t.Fatalf("AcceptInviteWithCognito calls = %d, want 0 without bearer auth", inviteAuth.calls)
	}
}

func TestAcceptInviteRequestOmitsPassword(t *testing.T) {
	inviteAuth := &fakeInviteAuthService{acceptInviteResult: domain.User{ID: "user-1", Email: "user@example.com", Active: true}}
	router := NewRouter(Dependencies{InviteAuthService: inviteAuth})

	response := performWithHeader(router, http.MethodPost, "/api/users/invitations:accept", `{"token":"invite-token","name":"Accepted","phone":"555","password":"should-not-be-accepted"}`, "Authorization", "Bearer id-token")
	assertStatus(t, response, http.StatusBadRequest)
	if inviteAuth.calls != 0 {
		t.Fatalf("AcceptInviteWithCognito calls = %d, want 0 when password field is submitted", inviteAuth.calls)
	}
}

func TestUserManagementRoutesMapErrors(t *testing.T) {
	superAdmin := domain.User{ID: "admin-1", Role: domain.UserRoleSuperAdmin, Active: true}

	tests := []struct {
		name   string
		auth   *fakeAuth
		err    error
		status int
	}{
		{name: "auth failure", auth: &fakeAuth{err: users.ErrUnauthorized}, status: http.StatusUnauthorized},
		{name: "forbidden", auth: &fakeAuth{actor: superAdmin}, err: users.ErrForbidden, status: http.StatusForbidden},
		{name: "not found", auth: &fakeAuth{actor: superAdmin}, err: users.ErrNotFound, status: http.StatusNotFound},
		{name: "duplicate", auth: &fakeAuth{actor: superAdmin}, err: users.ErrDuplicateEmail, status: http.StatusConflict},
		{name: "last admin", auth: &fakeAuth{actor: superAdmin}, err: users.ErrLastSuperAdmin, status: http.StatusConflict},
		{name: "validation", auth: &fakeAuth{actor: superAdmin}, err: users.ErrValidation, status: http.StatusBadRequest},
		{name: "invalid invite", auth: &fakeAuth{actor: superAdmin}, err: users.ErrInviteInvalid, status: http.StatusBadRequest},
		{name: "expired invite", auth: &fakeAuth{actor: superAdmin}, err: users.ErrInviteExpired, status: http.StatusBadRequest},
		{name: "unexpected", auth: &fakeAuth{actor: superAdmin}, err: errors.New("database down"), status: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &fakeUserService{listErr: tt.err}
			router := NewRouter(Dependencies{UserService: service, Auth: tt.auth})
			response := perform(router, http.MethodGet, "/api/users", "")
			assertStatus(t, response, tt.status)
			assertJSONPath(t, response, "error", http.StatusText(tt.status))
		})
	}
}

func TestNormalUserManagementAttemptReceivesDenial(t *testing.T) {
	normalUser := domain.User{ID: "user-1", Role: domain.UserRoleUser, Active: true}
	service := &fakeUserService{listErr: users.ErrForbidden}
	router := NewRouter(Dependencies{UserService: service, Auth: &fakeAuth{actor: normalUser}})

	response := perform(router, http.MethodGet, "/api/users", "")
	assertStatus(t, response, http.StatusForbidden)
	if service.listActor.ID != normalUser.ID {
		t.Fatalf("ListUsers actor ID = %q, want %q", service.listActor.ID, normalUser.ID)
	}
}

func TestBadJSONReturnsBadRequest(t *testing.T) {
	service := &fakeUserService{}
	router := NewRouter(Dependencies{
		UserService: service,
		Auth:        &fakeAuth{actor: domain.User{ID: "admin-1", Role: domain.UserRoleSuperAdmin, Active: true}},
	})

	response := perform(router, http.MethodPost, "/api/users", "{")
	assertStatus(t, response, http.StatusBadRequest)
	if service.createCalled {
		t.Fatal("CreateUser was called for invalid JSON")
	}
}

type fakeAuth struct {
	actor domain.User
	err   error
	calls int
}

func (f *fakeAuth) Actor(_ *http.Request) (domain.User, error) {
	f.calls++
	return f.actor, f.err
}

type fakeUserService struct {
	listUsersResult    []domain.User
	listErr            error
	createUserResult   domain.User
	createErr          error
	inviteResult       domain.Invitation
	inviteErr          error
	resendInviteResult domain.Invitation
	resendErr          error
	revokeErr          error
	acceptInviteResult domain.User
	acceptErr          error
	updateUserResult   domain.User
	updateErr          error
	updateOwnResult    domain.User
	updateOwnErr       error
	deleteErr          error

	listActor      domain.User
	createCalled   bool
	createActor    domain.User
	createInput    users.CreateUserInput
	inviteActor    domain.User
	inviteInput    users.InviteUserInput
	resendActor    domain.User
	resendInviteID domain.ID
	revokeActor    domain.User
	revokeInviteID domain.ID
	acceptToken    string
	acceptInput    users.AcceptInviteInput
	updateActor    domain.User
	updateUserID   domain.ID
	updateInput    users.UpdateUserInput
	updateOwnActor domain.User
	updateOwnInput users.UpdateOwnProfileInput
	deleteActor    domain.User
	deleteUserID   domain.ID
}

func (f *fakeUserService) ListUsers(_ context.Context, actor domain.User) ([]domain.User, error) {
	f.listActor = actor
	return f.listUsersResult, f.listErr
}

func (f *fakeUserService) CreateUser(_ context.Context, actor domain.User, input users.CreateUserInput) (domain.User, error) {
	f.createCalled = true
	f.createActor = actor
	f.createInput = input
	return f.createUserResult, f.createErr
}

func (f *fakeUserService) InviteUser(_ context.Context, actor domain.User, input users.InviteUserInput) (domain.Invitation, error) {
	f.inviteActor = actor
	f.inviteInput = input
	return f.inviteResult, f.inviteErr
}

func (f *fakeUserService) ResendInvite(_ context.Context, actor domain.User, inviteID domain.ID) (domain.Invitation, error) {
	f.resendActor = actor
	f.resendInviteID = inviteID
	return f.resendInviteResult, f.resendErr
}

func (f *fakeUserService) RevokeInvite(_ context.Context, actor domain.User, inviteID domain.ID) error {
	f.revokeActor = actor
	f.revokeInviteID = inviteID
	return f.revokeErr
}

func (f *fakeUserService) AcceptInvite(_ context.Context, token string, input users.AcceptInviteInput) (domain.User, error) {
	f.acceptToken = token
	f.acceptInput = input
	return f.acceptInviteResult, f.acceptErr
}

type fakeInviteAuthService struct {
	acceptInviteResult domain.User
	acceptErr          error
	rawToken           string
	inviteToken        string
	input              auth.AcceptInviteInput
	calls              int
}

func (f *fakeInviteAuthService) AcceptInviteWithCognito(_ context.Context, rawToken string, inviteToken string, input auth.AcceptInviteInput) (domain.User, error) {
	f.calls++
	f.rawToken = rawToken
	f.inviteToken = inviteToken
	f.input = input
	return f.acceptInviteResult, f.acceptErr
}

func (f *fakeUserService) UpdateUser(_ context.Context, actor domain.User, id domain.ID, input users.UpdateUserInput) (domain.User, error) {
	f.updateActor = actor
	f.updateUserID = id
	f.updateInput = input
	return f.updateUserResult, f.updateErr
}

func (f *fakeUserService) UpdateOwnProfile(_ context.Context, actor domain.User, input users.UpdateOwnProfileInput) (domain.User, error) {
	f.updateOwnActor = actor
	f.updateOwnInput = input
	return f.updateOwnResult, f.updateOwnErr
}

func (f *fakeUserService) DeleteUser(_ context.Context, actor domain.User, id domain.ID) error {
	f.deleteActor = actor
	f.deleteUserID = id
	return f.deleteErr
}

func perform(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, status, response.Body.String())
	}
}

func assertJSONPath(t *testing.T, response *httptest.ResponseRecorder, path string, want any) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, response.Body.String())
	}
	got, ok := getPath(body, path)
	if !ok {
		t.Fatalf("path %q missing in %v", path, body)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("path %q = %#v, want %#v", path, got, want)
	}
}

func bodyHasKey(t *testing.T, response *httptest.ResponseRecorder, key string) bool {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return hasKey(body, key)
}

func getPath(value any, path string) (any, bool) {
	current := value
	for _, part := range bytes.Split([]byte(path), []byte(".")) {
		switch typed := current.(type) {
		case map[string]any:
			next, ok := typed[string(part)]
			if !ok {
				return nil, false
			}
			current = next
		case []any:
			if len(part) != 1 || part[0] < '0' || part[0] > '9' {
				return nil, false
			}
			index := int(part[0] - '0')
			if index >= len(typed) {
				return nil, false
			}
			current = typed[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func hasKey(value any, key string) bool {
	switch typed := value.(type) {
	case map[string]any:
		for k, v := range typed {
			if k == key || hasKey(v, key) {
				return true
			}
		}
	case []any:
		for _, v := range typed {
			if hasKey(v, key) {
				return true
			}
		}
	}
	return false
}
