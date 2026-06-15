package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

type UserService interface {
	ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error)
	CreateUser(ctx context.Context, actor domain.User, input users.CreateUserInput) (domain.User, error)
	InviteUser(ctx context.Context, actor domain.User, input users.InviteUserInput) (domain.Invitation, error)
	ResendInvite(ctx context.Context, actor domain.User, inviteID domain.ID) (domain.Invitation, error)
	RevokeInvite(ctx context.Context, actor domain.User, inviteID domain.ID) error
	AcceptInvite(ctx context.Context, token string, input users.AcceptInviteInput) (domain.User, error)
	UpdateUser(ctx context.Context, actor domain.User, id domain.ID, input users.UpdateUserInput) (domain.User, error)
	UpdateOwnProfile(ctx context.Context, actor domain.User, input users.UpdateOwnProfileInput) (domain.User, error)
	DeleteUser(ctx context.Context, actor domain.User, id domain.ID) error
}

type InviteAuthService interface {
	AcceptInviteWithCognito(ctx context.Context, rawToken string, inviteToken string, input auth.AcceptInviteInput) (domain.User, error)
}

func registerUserRoutes(mux *http.ServeMux, deps Dependencies) {
	handlers := userHandlers{deps: deps}
	mux.HandleFunc("GET /api/users", handlers.listUsers)
	mux.HandleFunc("POST /api/users", handlers.createUser)
	mux.HandleFunc("PATCH /api/users/{id}", handlers.updateUser)
	mux.HandleFunc("DELETE /api/users/{id}", handlers.deleteUser)
	mux.HandleFunc("POST /api/users/invitations", handlers.inviteUser)
	mux.HandleFunc("POST /api/users/invitations/{operation}", handlers.invitationOperation)
	mux.HandleFunc("POST /api/users/invitations:accept", handlers.acceptInvite)
	mux.HandleFunc("GET /api/me", handlers.getMe)
	mux.HandleFunc("PATCH /api/me", handlers.updateMe)
}

type userHandlers struct {
	deps Dependencies
}

func (h userHandlers) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	result, err := service.ListUsers(r.Context(), actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": userDTOs(result)})
}

func (h userHandlers) createUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var request createUserRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	user, err := service.CreateUser(r.Context(), actor, users.CreateUserInput{
		Email:   request.Email,
		Name:    request.Name,
		Company: request.Company,
		Phone:   request.Phone,
		Notes:   request.Notes,
		Role:    request.Role,
		Active:  request.Active,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": newUserDTO(user)})
}

func (h userHandlers) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var request updateUserRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	user, err := service.UpdateUser(r.Context(), actor, domain.ID(r.PathValue("id")), users.UpdateUserInput{
		Email:   request.Email,
		Name:    request.Name,
		Company: request.Company,
		Phone:   request.Phone,
		Notes:   request.Notes,
		Role:    request.Role,
		Active:  request.Active,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserDTO(user)})
}

func (h userHandlers) deleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	if err := service.DeleteUser(r.Context(), actor, domain.ID(r.PathValue("id"))); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h userHandlers) inviteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var request inviteUserRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	invite, err := service.InviteUser(r.Context(), actor, users.InviteUserInput{
		Email: request.Email,
		Role:  request.Role,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"invitation": newInvitationDTO(invite)})
}

func (h userHandlers) invitationOperation(w http.ResponseWriter, r *http.Request) {
	operation := r.PathValue("operation")
	switch {
	case strings.HasSuffix(operation, ":resend"):
		h.resendInvite(w, r, domain.ID(strings.TrimSuffix(operation, ":resend")))
	case strings.HasSuffix(operation, ":revoke"):
		h.revokeInvite(w, r, domain.ID(strings.TrimSuffix(operation, ":revoke")))
	default:
		writeError(w, http.StatusNotFound)
	}
}

func (h userHandlers) resendInvite(w http.ResponseWriter, r *http.Request, inviteID domain.ID) {
	if inviteID == "" {
		writeError(w, http.StatusNotFound)
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	invite, err := service.ResendInvite(r.Context(), actor, inviteID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitation": newInvitationDTO(invite)})
}

func (h userHandlers) revokeInvite(w http.ResponseWriter, r *http.Request, inviteID domain.ID) {
	if inviteID == "" {
		writeError(w, http.StatusNotFound)
		return
	}
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	if err := service.RevokeInvite(r.Context(), actor, inviteID); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h userHandlers) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var request acceptInviteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service := h.deps.InviteAuthService
	if service == nil {
		writeError(w, http.StatusNotImplemented)
		return
	}
	rawToken, ok := bearerToken(r)
	if !ok {
		writeError(w, http.StatusUnauthorized)
		return
	}
	user, err := service.AcceptInviteWithCognito(r.Context(), rawToken, request.Token, auth.AcceptInviteInput{
		Name:    request.Name,
		Company: request.Company,
		Phone:   request.Phone,
		Notes:   request.Notes,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserDTO(user)})
}

func bearerToken(r *http.Request) (string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return "", false
	}
	return parts[1], true
}

func (h userHandlers) getMe(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserDTO(actor)})
}

func (h userHandlers) updateMe(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var request updateOwnProfileRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	service, ok := h.service(w)
	if !ok {
		return
	}
	user, err := service.UpdateOwnProfile(r.Context(), actor, users.UpdateOwnProfileInput{
		Name:    request.Name,
		Company: request.Company,
		Phone:   request.Phone,
		Notes:   request.Notes,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": newUserDTO(user)})
}

func (h userHandlers) actor(w http.ResponseWriter, r *http.Request) (domain.User, bool) {
	if h.deps.Auth == nil {
		writeError(w, http.StatusUnauthorized)
		return domain.User{}, false
	}
	actor, err := h.deps.Auth.Actor(r)
	if err != nil {
		writeAuthError(w, err)
		return domain.User{}, false
	}
	if !actor.Active {
		writeServiceError(w, users.ErrForbidden)
		return domain.User{}, false
	}
	return actor, true
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrAccountNotProvisioned):
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error":   "account_not_provisioned",
			"message": "Account is not provisioned",
		})
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrInvalidToken), errors.Is(err, users.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized)
	default:
		writeError(w, http.StatusUnauthorized)
	}
}

func (h userHandlers) service(w http.ResponseWriter) (UserService, bool) {
	if h.deps.UserService == nil {
		writeError(w, http.StatusInternalServerError)
		return nil, false
	}
	return h.deps.UserService, true
}

type createUserRequest struct {
	Email   string          `json:"email"`
	Name    string          `json:"name"`
	Company string          `json:"company"`
	Phone   string          `json:"phone"`
	Notes   string          `json:"notes"`
	Role    domain.UserRole `json:"role"`
	Active  bool            `json:"active"`
}

type inviteUserRequest struct {
	Email string          `json:"email"`
	Role  domain.UserRole `json:"role"`
}

type updateUserRequest struct {
	Email   string           `json:"email"`
	Name    string           `json:"name"`
	Company string           `json:"company"`
	Phone   string           `json:"phone"`
	Notes   string           `json:"notes"`
	Role    *domain.UserRole `json:"role"`
	Active  *bool            `json:"active"`
}

type acceptInviteRequest struct {
	Token   string `json:"token"`
	Name    string `json:"name"`
	Company string `json:"company"`
	Phone   string `json:"phone"`
	Notes   string `json:"notes"`
}

type updateOwnProfileRequest struct {
	Name    string `json:"name"`
	Company string `json:"company"`
	Phone   string `json:"phone"`
	Notes   string `json:"notes"`
}

type userDTO struct {
	ID        domain.ID       `json:"id,omitempty"`
	Email     string          `json:"email"`
	Name      string          `json:"name"`
	Company   string          `json:"company"`
	Phone     string          `json:"phone"`
	Notes     string          `json:"notes"`
	Role      domain.UserRole `json:"role"`
	Active    bool            `json:"active"`
	CreatedAt *time.Time      `json:"created_at,omitempty"`
	UpdatedAt *time.Time      `json:"updated_at,omitempty"`
}

type invitationDTO struct {
	ID              domain.ID               `json:"id,omitempty"`
	Email           string                  `json:"email"`
	Role            domain.UserRole         `json:"role"`
	Status          domain.InvitationStatus `json:"status"`
	ExpiresAt       *time.Time              `json:"expires_at,omitempty"`
	CreatedAt       *time.Time              `json:"created_at,omitempty"`
	UpdatedAt       *time.Time              `json:"updated_at,omitempty"`
	AcceptedAt      *time.Time              `json:"accepted_at,omitempty"`
	RevokedAt       *time.Time              `json:"revoked_at,omitempty"`
	InvitedByUserID domain.ID               `json:"invited_by_user_id,omitempty"`
}

func userDTOs(users []domain.User) []userDTO {
	result := make([]userDTO, 0, len(users))
	for _, user := range users {
		result = append(result, newUserDTO(user))
	}
	return result
}

func newUserDTO(user domain.User) userDTO {
	return userDTO{
		ID:        user.ID,
		Email:     user.Email,
		Name:      user.Name,
		Company:   user.Company,
		Phone:     user.Phone,
		Notes:     user.Notes,
		Role:      user.Role,
		Active:    user.Active,
		CreatedAt: timePtr(user.CreatedAt),
		UpdatedAt: timePtr(user.UpdatedAt),
	}
}

func newInvitationDTO(invite domain.Invitation) invitationDTO {
	return invitationDTO{
		ID:              invite.ID,
		Email:           invite.Email,
		Role:            invite.Role,
		Status:          invite.Status,
		ExpiresAt:       timePtr(invite.ExpiresAt),
		CreatedAt:       timePtr(invite.CreatedAt),
		UpdatedAt:       timePtr(invite.UpdatedAt),
		AcceptedAt:      invite.AcceptedAt,
		RevokedAt:       invite.RevokedAt,
		InvitedByUserID: invite.InvitedByUserID,
	}
}

func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad Request"})
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad Request"})
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrInvalidToken):
		writeError(w, http.StatusUnauthorized)
	case errors.Is(err, users.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized)
	case errors.Is(err, users.ErrForbidden):
		writeError(w, http.StatusForbidden)
	case errors.Is(err, devices.ErrForbidden):
		writeError(w, http.StatusForbidden)
	case errors.Is(err, users.ErrNotFound):
		writeError(w, http.StatusNotFound)
	case errors.Is(err, users.ErrDuplicateEmail), errors.Is(err, users.ErrLastSuperAdmin):
		writeError(w, http.StatusConflict)
	case devices.IsAuthError(err):
		writeError(w, http.StatusUnauthorized)
	case errors.Is(err, auth.ErrValidation), errors.Is(err, auth.ErrInviteEmailMismatch):
		writeError(w, http.StatusBadRequest)
	case isDeviceClientError(err):
		writeError(w, http.StatusBadRequest)
	case errors.Is(err, users.ErrValidation), errors.Is(err, users.ErrInviteInvalid), errors.Is(err, users.ErrInviteExpired):
		writeError(w, http.StatusBadRequest)
	case errors.Is(err, users.ErrNotImplemented), errors.Is(err, auth.ErrNotImplemented), errors.Is(err, devices.ErrNotImplemented):
		writeError(w, http.StatusNotImplemented)
	default:
		writeError(w, http.StatusInternalServerError)
	}
}

func writeError(w http.ResponseWriter, status int) {
	writeJSON(w, status, map[string]string{"error": http.StatusText(status)})
}
