package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func (r *UserRepository) FindUserByCognitoSub(ctx context.Context, sub string) (domain.User, error) {
	if strings.TrimSpace(sub) == "" {
		return domain.User{}, auth.ErrAccountNotProvisioned
	}
	user, err := scanUser(r.db.QueryRow(ctx, `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at
		FROM users
		WHERE cognito_sub = $1
	`, sub))
	if err != nil {
		if errors.Is(err, users.ErrNotFound) {
			return domain.User{}, auth.ErrAccountNotProvisioned
		}
		return domain.User{}, err
	}
	return user, nil
}

func (r *UserRepository) BootstrapSuperAdminIfNone(ctx context.Context, claims auth.Claims, now time.Time) (domain.User, error) {
	if strings.TrimSpace(claims.Subject) == "" || strings.TrimSpace(claims.Email) == "" {
		return domain.User{}, auth.ErrInvalidToken
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer rollback(ctx, tx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('auth_bootstrap_super_admin'))`); err != nil {
		return domain.User{}, err
	}
	count, err := lockActiveSuperAdmins(ctx, tx)
	if err != nil {
		return domain.User{}, err
	}
	if count > 0 {
		return domain.User{}, auth.ErrAccountNotProvisioned
	}
	email := domain.NormalizeEmail(claims.Email)
	if err := lockEmail(ctx, tx, email); err != nil {
		return domain.User{}, err
	}

	existing, err := findUserByEmailTx(ctx, tx, email, true)
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		return domain.User{}, err
	}
	var user domain.User
	if errors.Is(err, users.ErrNotFound) {
		user = prepareUserForWrite(domain.User{
			Email:      email,
			CognitoSub: claims.Subject,
			Role:       domain.UserRoleSuperAdmin,
			Active:     true,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
		user, err = scanUser(tx.QueryRow(ctx, `
			INSERT INTO users (id, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, true, $10, $11)
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at
		`, user.ID, user.Email, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.CreatedAt, user.UpdatedAt))
	} else {
		existing.CognitoSub = claims.Subject
		existing.Role = domain.UserRoleSuperAdmin
		existing.Active = true
		existing.UpdatedAt = now
		user, err = scanUser(tx.QueryRow(ctx, `
			UPDATE users
			SET cognito_sub = $2,
			    role = $3,
			    active = true,
			    updated_at = $4
			WHERE id = $1::uuid
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at
		`, existing.ID, existing.CognitoSub, existing.Role, existing.UpdatedAt))
	}
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r *UserRepository) AcceptInvitationWithCognito(ctx context.Context, invite domain.Invitation, user domain.User) (domain.User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer rollback(ctx, tx)

	lockedInvite, err := findInvitationByIDTx(ctx, tx, invite.ID, true)
	if err != nil {
		if errors.Is(err, users.ErrNotFound) {
			return domain.User{}, users.ErrInviteInvalid
		}
		return domain.User{}, err
	}
	if lockedInvite.TokenHash != invite.TokenHash || lockedInvite.Status != domain.InvitationStatusPending {
		return domain.User{}, users.ErrInviteInvalid
	}
	acceptedAt := user.UpdatedAt
	if !invite.UpdatedAt.IsZero() {
		acceptedAt = invite.UpdatedAt
	}
	if acceptedAt.IsZero() {
		acceptedAt = time.Now().UTC()
	}
	if !acceptedAt.Before(lockedInvite.ExpiresAt) {
		return domain.User{}, users.ErrInviteExpired
	}
	if err := lockEmail(ctx, tx, lockedInvite.Email); err != nil {
		return domain.User{}, err
	}

	user.Email = lockedInvite.Email
	user.Role = lockedInvite.Role
	user.Active = true
	user.UpdatedAt = acceptedAt
	if user.CreatedAt.IsZero() {
		user.CreatedAt = acceptedAt
	}
	existing, err := findUserByEmailTx(ctx, tx, lockedInvite.Email, true)
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		return domain.User{}, err
	}
	var accepted domain.User
	if errors.Is(err, users.ErrNotFound) {
		user = prepareUserForWrite(user)
		accepted, err = scanUser(tx.QueryRow(ctx, `
			INSERT INTO users (id, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, true, $10, $11)
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at
		`, user.ID, user.Email, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.CreatedAt, user.UpdatedAt))
	} else {
		user.ID = existing.ID
		accepted, err = scanUser(tx.QueryRow(ctx, `
			UPDATE users
			SET cognito_sub = $2,
			    display_name = $3,
			    name = $4,
			    company = $5,
			    phone = $6,
			    notes = $7,
			    role = $8,
			    active = true,
			    updated_at = $9
			WHERE id = $1::uuid
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, created_at, updated_at
		`, user.ID, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.UpdatedAt))
	}
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE user_invitations
		SET status = $2, accepted_at = $3, updated_at = $3
		WHERE id = $1::uuid AND status = $4
	`, lockedInvite.ID, domain.InvitationStatusAccepted, acceptedAt, domain.InvitationStatusPending)
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.User{}, users.ErrInviteInvalid
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}
	return accepted, nil
}
