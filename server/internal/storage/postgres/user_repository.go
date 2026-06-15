package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		FROM users
		ORDER BY created_at, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.User
	for rows.Next() {
		user, err := scanUserWithDefaultTimezone(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *UserRepository) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	user = prepareUserForWrite(user)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer rollback(ctx, tx)

	if err := lockEmail(ctx, tx, user.Email); err != nil {
		return domain.User{}, err
	}
	if _, err := findPendingInvitationByEmailTx(ctx, tx, user.Email); err == nil {
		return domain.User{}, users.ErrDuplicateEmail
	} else if !errors.Is(err, users.ErrNotFound) {
		return domain.User{}, err
	}

	created, err := scanUserWithDefaultTimezone(tx.QueryRow(ctx, `
		INSERT INTO users (id, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
	`, user.ID, user.Email, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.Active, user.DefaultTimezone, user.CreatedAt, user.UpdatedAt))
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}
	return created, nil
}

func (r *UserRepository) FindUserByID(ctx context.Context, id domain.ID) (domain.User, error) {
	user, err := scanUserWithDefaultTimezone(r.db.QueryRow(ctx, `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`, id))
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	return user, nil
}

func (r *UserRepository) FindUserByEmail(ctx context.Context, email string) (domain.User, error) {
	user, err := scanUserWithDefaultTimezone(r.db.QueryRow(ctx, `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		FROM users
		WHERE normalized_email = $1
	`, domain.NormalizeEmail(email)))
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	return user, nil
}

func (r *UserRepository) UpdateUser(ctx context.Context, user domain.User) (domain.User, error) {
	user = prepareUserForWrite(user)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer rollback(ctx, tx)

	existing, err := findUserByIDTx(ctx, tx, user.ID, false)
	if err != nil {
		return domain.User{}, err
	}
	if existing.Role == domain.UserRoleSuperAdmin && existing.Active &&
		(user.Role != domain.UserRoleSuperAdmin || !user.Active) {
		count, err := lockActiveSuperAdmins(ctx, tx)
		if err != nil {
			return domain.User{}, err
		}
		if count <= 1 {
			return domain.User{}, users.ErrLastSuperAdmin
		}
	}
	if domain.NormalizeEmail(existing.Email) != domain.NormalizeEmail(user.Email) {
		if err := lockEmail(ctx, tx, user.Email); err != nil {
			return domain.User{}, err
		}
		if _, err := findPendingInvitationByEmailTx(ctx, tx, user.Email); err == nil {
			return domain.User{}, users.ErrDuplicateEmail
		} else if !errors.Is(err, users.ErrNotFound) {
			return domain.User{}, err
		}
	}

	updated, err := scanUserWithDefaultTimezone(tx.QueryRow(ctx, `
		UPDATE users
		SET email = $2,
		    cognito_sub = $3,
		    display_name = $4,
		    name = $5,
		    company = $6,
		    phone = $7,
		    notes = $8,
		    role = $9,
		    active = $10,
		    default_timezone = $11,
		    updated_at = $12
		WHERE id = $1::uuid
		RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
	`, user.ID, user.Email, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.Active, user.DefaultTimezone, user.UpdatedAt))
	if err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}
	return updated, nil
}

func (r *UserRepository) DeleteUser(ctx context.Context, id domain.ID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)

	existing, err := findUserByIDTx(ctx, tx, id, false)
	if err != nil {
		return err
	}
	if existing.Role == domain.UserRoleSuperAdmin && existing.Active {
		count, err := lockActiveSuperAdmins(ctx, tx)
		if err != nil {
			return err
		}
		if count <= 1 {
			return users.ErrLastSuperAdmin
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id)
	if err != nil {
		return mapPostgresError(err)
	}
	if tag.RowsAffected() == 0 {
		return users.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (r *UserRepository) CountActiveSuperAdmins(ctx context.Context) (int, error) {
	var count int
	if err := r.db.QueryRow(ctx, `
		SELECT count(*)
		FROM users
		WHERE role = $1 AND active = true
	`, domain.UserRoleSuperAdmin).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (r *UserRepository) CreateInvitation(ctx context.Context, invite domain.Invitation) (domain.Invitation, error) {
	invite = prepareInvitationForWrite(invite)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Invitation{}, err
	}
	defer rollback(ctx, tx)

	if err := lockEmail(ctx, tx, invite.Email); err != nil {
		return domain.Invitation{}, err
	}
	if _, err := findUserByEmailTx(ctx, tx, invite.Email, false); err == nil {
		return domain.Invitation{}, users.ErrDuplicateEmail
	} else if !errors.Is(err, users.ErrNotFound) {
		return domain.Invitation{}, err
	}

	created, err := scanInvitation(tx.QueryRow(ctx, `
		INSERT INTO user_invitations (
			id, email, role, token_hash, invited_by_user_id, status,
			created_at, expires_at, accepted_at, revoked_at, updated_at
		)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11)
		RETURNING id::text, email, role, token_hash, invited_by_user_id::text, status,
		          created_at, expires_at, accepted_at, revoked_at, updated_at
	`, invite.ID, invite.Email, invite.Role, invite.TokenHash, invite.InvitedByUserID, invite.Status,
		invite.CreatedAt, invite.ExpiresAt, invite.AcceptedAt, invite.RevokedAt, invite.UpdatedAt))
	if err != nil {
		return domain.Invitation{}, mapPostgresError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Invitation{}, err
	}
	return created, nil
}

func (r *UserRepository) FindInvitationByID(ctx context.Context, id domain.ID) (domain.Invitation, error) {
	invite, err := scanInvitation(r.db.QueryRow(ctx, `
		SELECT id::text, email, role, token_hash, invited_by_user_id::text, status,
		       created_at, expires_at, accepted_at, revoked_at, updated_at
		FROM user_invitations
		WHERE id = $1::uuid
	`, id))
	if err != nil {
		return domain.Invitation{}, mapPostgresError(err)
	}
	return invite, nil
}

func (r *UserRepository) FindInvitationByTokenHash(ctx context.Context, tokenHash string) (domain.Invitation, error) {
	invite, err := scanInvitation(r.db.QueryRow(ctx, `
		SELECT id::text, email, role, token_hash, invited_by_user_id::text, status,
		       created_at, expires_at, accepted_at, revoked_at, updated_at
		FROM user_invitations
		WHERE token_hash = $1
	`, tokenHash))
	if err != nil {
		return domain.Invitation{}, mapPostgresError(err)
	}
	return invite, nil
}

func (r *UserRepository) FindPendingInvitationByEmail(ctx context.Context, email string) (domain.Invitation, error) {
	invite, err := findPendingInvitationByEmailTx(ctx, r.db, email)
	if err != nil {
		return domain.Invitation{}, err
	}
	return invite, nil
}

func (r *UserRepository) UpdateInvitation(ctx context.Context, invite domain.Invitation) (domain.Invitation, error) {
	invite = prepareInvitationForWrite(invite)
	updated, err := scanInvitation(r.db.QueryRow(ctx, `
		UPDATE user_invitations
		SET email = $2,
		    role = $3,
		    token_hash = $4,
		    invited_by_user_id = $5::uuid,
		    status = $6,
		    expires_at = $7,
		    accepted_at = $8,
		    revoked_at = $9,
		    updated_at = $10
		WHERE id = $1::uuid
		RETURNING id::text, email, role, token_hash, invited_by_user_id::text, status,
		          created_at, expires_at, accepted_at, revoked_at, updated_at
	`, invite.ID, invite.Email, invite.Role, invite.TokenHash, invite.InvitedByUserID, invite.Status,
		invite.ExpiresAt, invite.AcceptedAt, invite.RevokedAt, invite.UpdatedAt))
	if err != nil {
		return domain.Invitation{}, mapPostgresError(err)
	}
	return updated, nil
}

func (r *UserRepository) AcceptInvitation(ctx context.Context, invite domain.Invitation, user domain.User) (domain.User, error) {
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
		accepted, err = scanUserWithDefaultTimezone(tx.QueryRow(ctx, `
			INSERT INTO users (id, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, true, $10, $11, $12)
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		`, user.ID, user.Email, user.CognitoSub, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.DefaultTimezone, user.CreatedAt, user.UpdatedAt))
	} else {
		user.ID = existing.ID
		user.CognitoSub = existing.CognitoSub
		user.DefaultTimezone = existing.DefaultTimezone
		accepted, err = scanUserWithDefaultTimezone(tx.QueryRow(ctx, `
			UPDATE users
			SET display_name = $2,
			    name = $3,
			    company = $4,
			    phone = $5,
			    notes = $6,
			    role = $7,
			    active = true,
			    updated_at = $8
			WHERE id = $1::uuid
			RETURNING id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		`, user.ID, displayNameFor(user), user.Name, user.Company, user.Phone, user.Notes, user.Role, user.UpdatedAt))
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

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (domain.User, error) {
	var user domain.User
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.CognitoSub,
		&user.DisplayName,
		&user.Name,
		&user.Company,
		&user.Phone,
		&user.Notes,
		&user.Role,
		&user.Active,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	return user, nil
}

func scanUserWithDefaultTimezone(row rowScanner) (domain.User, error) {
	var user domain.User
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.CognitoSub,
		&user.DisplayName,
		&user.Name,
		&user.Company,
		&user.Phone,
		&user.Notes,
		&user.Role,
		&user.Active,
		&user.DefaultTimezone,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return domain.User{}, mapPostgresError(err)
	}
	return user, nil
}

func scanInvitation(row rowScanner) (domain.Invitation, error) {
	var invite domain.Invitation
	var acceptedAt pgtype.Timestamptz
	var revokedAt pgtype.Timestamptz
	if err := row.Scan(
		&invite.ID,
		&invite.Email,
		&invite.Role,
		&invite.TokenHash,
		&invite.InvitedByUserID,
		&invite.Status,
		&invite.CreatedAt,
		&invite.ExpiresAt,
		&acceptedAt,
		&revokedAt,
		&invite.UpdatedAt,
	); err != nil {
		return domain.Invitation{}, mapPostgresError(err)
	}
	if acceptedAt.Valid {
		value := acceptedAt.Time
		invite.AcceptedAt = &value
	}
	if revokedAt.Valid {
		value := revokedAt.Time
		invite.RevokedAt = &value
	}
	return invite, nil
}

func findUserByIDTx(ctx context.Context, q queryer, id domain.ID, forUpdate bool) (domain.User, error) {
	sql := `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		FROM users
		WHERE id = $1::uuid
	`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	user, err := scanUserWithDefaultTimezone(q.QueryRow(ctx, sql, id))
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func findUserByEmailTx(ctx context.Context, q queryer, email string, forUpdate bool) (domain.User, error) {
	sql := `
		SELECT id::text, email, cognito_sub, display_name, name, company, phone, notes, role, active, default_timezone, created_at, updated_at
		FROM users
		WHERE normalized_email = $1
	`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	user, err := scanUserWithDefaultTimezone(q.QueryRow(ctx, sql, domain.NormalizeEmail(email)))
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func findInvitationByIDTx(ctx context.Context, q queryer, id domain.ID, forUpdate bool) (domain.Invitation, error) {
	sql := `
		SELECT id::text, email, role, token_hash, invited_by_user_id::text, status,
		       created_at, expires_at, accepted_at, revoked_at, updated_at
		FROM user_invitations
		WHERE id = $1::uuid
	`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	invite, err := scanInvitation(q.QueryRow(ctx, sql, id))
	if err != nil {
		return domain.Invitation{}, err
	}
	return invite, nil
}

func findPendingInvitationByEmailTx(ctx context.Context, q queryer, email string) (domain.Invitation, error) {
	invite, err := scanInvitation(q.QueryRow(ctx, `
		SELECT id::text, email, role, token_hash, invited_by_user_id::text, status,
		       created_at, expires_at, accepted_at, revoked_at, updated_at
		FROM user_invitations
		WHERE normalized_email = $1 AND status = $2
	`, domain.NormalizeEmail(email), domain.InvitationStatusPending))
	if err != nil {
		return domain.Invitation{}, err
	}
	return invite, nil
}

func lockActiveSuperAdmins(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM users
		WHERE role = $1 AND active = true
		ORDER BY id
		FOR UPDATE
	`, domain.UserRoleSuperAdmin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return count, nil
}

func lockEmail(ctx context.Context, tx pgx.Tx, email string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, domain.NormalizeEmail(email))
	return err
}

func prepareUserForWrite(user domain.User) domain.User {
	user.Email = domain.NormalizeEmail(user.Email)
	user.CognitoSub = strings.TrimSpace(user.CognitoSub)
	if user.ID == "" {
		user.ID = domain.ID(newUUID())
	}
	if user.Role == "" {
		user.Role = domain.UserRoleUser
	}
	now := time.Now().UTC()
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	if user.UpdatedAt.IsZero() {
		user.UpdatedAt = user.CreatedAt
	}
	return user
}

func prepareInvitationForWrite(invite domain.Invitation) domain.Invitation {
	invite.Email = domain.NormalizeEmail(invite.Email)
	if invite.ID == "" {
		invite.ID = domain.ID(newUUID())
	}
	if invite.Role == "" {
		invite.Role = domain.UserRoleUser
	}
	if invite.Status == "" {
		invite.Status = domain.InvitationStatusPending
	}
	now := time.Now().UTC()
	if invite.CreatedAt.IsZero() {
		invite.CreatedAt = now
	}
	if invite.ExpiresAt.IsZero() {
		invite.ExpiresAt = invite.CreatedAt.Add(7 * 24 * time.Hour)
	}
	if invite.UpdatedAt.IsZero() {
		invite.UpdatedAt = invite.CreatedAt
	}
	return invite
}

func displayNameFor(user domain.User) string {
	if user.DisplayName != "" {
		return user.DisplayName
	}
	return user.Name
}

func rollback(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}

func mapPostgresError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return users.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			if strings.Contains(pgErr.ConstraintName, "email") {
				return users.ErrDuplicateEmail
			}
			return users.ErrValidation
		case "23503", "23514", "22P02":
			return users.ErrValidation
		}
	}
	return err
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
