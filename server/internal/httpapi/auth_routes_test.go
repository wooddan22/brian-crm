package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/domain"
)

func TestAuthRoutesKeepHealthzPublic(t *testing.T) {
	authenticator := &fakeCountingAuthenticator{}
	router := NewRouter(Dependencies{Auth: authenticator})

	response := perform(router, http.MethodGet, "/healthz", "")
	assertStatus(t, response, http.StatusOK)
	if authenticator.calls != 0 {
		t.Fatalf("healthz auth calls = %d, want 0", authenticator.calls)
	}
}

func TestAuthRoutesDenyProtectedHumanRoutesWithoutBearerToken(t *testing.T) {
	router := NewRouter(Dependencies{Auth: NewHumanBearerAuthenticator(fakeHumanAuthService{})})

	response := perform(router, http.MethodGet, "/api/me", "")
	assertStatus(t, response, http.StatusUnauthorized)
}

func TestAuthRoutesGetMeReturnsLinkedLocalUser(t *testing.T) {
	user := domain.User{ID: "user-1", Email: "user@example.com", Role: domain.UserRoleUser, Active: true}
	service := fakeHumanAuthService{user: user}
	router := NewRouter(Dependencies{Auth: NewHumanBearerAuthenticator(service)})

	response := performWithHeader(router, http.MethodGet, "/api/me", "", "Authorization", "Bearer id-token")
	assertStatus(t, response, http.StatusOK)
	assertJSONPath(t, response, "user.email", "user@example.com")
}

func TestAuthRoutesMapAccountNotProvisioned(t *testing.T) {
	service := fakeHumanAuthService{err: auth.ErrAccountNotProvisioned}
	router := NewRouter(Dependencies{Auth: NewHumanBearerAuthenticator(service)})

	response := performWithHeader(router, http.MethodGet, "/api/me", "", "Authorization", "Bearer id-token")
	assertStatus(t, response, http.StatusForbidden)
	assertJSONPath(t, response, "error", "account_not_provisioned")
}

type fakeCountingAuthenticator struct {
	calls int
}

func (f *fakeCountingAuthenticator) Actor(*http.Request) (domain.User, error) {
	f.calls++
	return domain.User{}, errors.New("unexpected auth")
}

type fakeHumanAuthService struct {
	user domain.User
	err  error
}

func (f fakeHumanAuthService) AuthenticateHuman(context.Context, string) (domain.User, error) {
	return f.user, f.err
}

func performWithHeader(handler http.Handler, method, path, body, key, value string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set(key, value)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
