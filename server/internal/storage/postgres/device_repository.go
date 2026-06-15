package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
)

type DeviceRepository struct {
	db *pgxpool.Pool
}

func NewDeviceRepository(db *pgxpool.Pool) *DeviceRepository {
	return &DeviceRepository{db: db}
}

func (r *DeviceRepository) CreatePairingCode(ctx context.Context, code domain.DevicePairingCode) (domain.DevicePairingCode, error) {
	code = preparePairingCodeForWrite(code)
	created, err := scanPairingCode(r.db.QueryRow(ctx, `
		INSERT INTO device_pairing_codes (id, user_id, code_hash, created_at, expires_at, consumed_at, consumed_device_id)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid)
		RETURNING id::text, user_id::text, code_hash, created_at, expires_at, consumed_at, consumed_device_id::text
	`, code.ID, code.UserID, code.CodeHash, code.CreatedAt, code.ExpiresAt, code.ConsumedAt, code.ConsumedDeviceID))
	if err != nil {
		return domain.DevicePairingCode{}, mapDevicePostgresError(err)
	}
	return created, nil
}

func (r *DeviceRepository) FindPairingCodeByCodeHash(ctx context.Context, codeHash string) (domain.DevicePairingCode, error) {
	code, err := scanPairingCode(r.db.QueryRow(ctx, `
		SELECT id::text, user_id::text, code_hash, created_at, expires_at, consumed_at, consumed_device_id::text
		FROM device_pairing_codes
		WHERE code_hash = $1
	`, codeHash))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DevicePairingCode{}, devices.ErrInvalidPairingCode
		}
		return domain.DevicePairingCode{}, mapDevicePostgresError(err)
	}
	return code, nil
}

func (r *DeviceRepository) ConsumePairingCodeAndCreateDevice(ctx context.Context, codeHash string, now time.Time, device domain.SyncDevice) (domain.SyncDevice, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.SyncDevice{}, err
	}
	defer rollback(ctx, tx)

	code, err := scanPairingCode(tx.QueryRow(ctx, `
		SELECT id::text, user_id::text, code_hash, created_at, expires_at, consumed_at, consumed_device_id::text
		FROM device_pairing_codes
		WHERE code_hash = $1
		FOR UPDATE
	`, codeHash))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SyncDevice{}, devices.ErrInvalidPairingCode
		}
		return domain.SyncDevice{}, mapDevicePostgresError(err)
	}
	if code.ConsumedAt != nil {
		return domain.SyncDevice{}, devices.ErrInvalidPairingCode
	}
	if !now.Before(code.ExpiresAt) {
		return domain.SyncDevice{}, devices.ErrExpiredPairingCode
	}

	device.UserID = code.UserID
	device = prepareDeviceForWrite(device)
	created, err := scanDevice(tx.QueryRow(ctx, `
		INSERT INTO sync_devices (
			id, user_id, name, hostname, platform, app_version, token_hash,
			last_used_at, revoked_at, created_at, updated_at
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id::text, user_id::text, name, hostname, platform, app_version, token_hash,
		          last_used_at, revoked_at, created_at, updated_at
	`, device.ID, device.UserID, device.Name, device.Hostname, device.Platform, device.AppVersion, device.TokenHash,
		device.LastUsedAt, device.RevokedAt, device.CreatedAt, device.UpdatedAt))
	if err != nil {
		return domain.SyncDevice{}, mapDevicePostgresError(err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE device_pairing_codes
		SET consumed_at = $2, consumed_device_id = $3::uuid
		WHERE id = $1::uuid AND consumed_at IS NULL
	`, code.ID, now, created.ID)
	if err != nil {
		return domain.SyncDevice{}, mapDevicePostgresError(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.SyncDevice{}, devices.ErrInvalidPairingCode
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SyncDevice{}, err
	}
	return created, nil
}

func (r *DeviceRepository) FindDeviceByTokenHash(ctx context.Context, tokenHash string) (domain.SyncDevice, error) {
	device, err := scanDevice(r.db.QueryRow(ctx, `
		SELECT id::text, user_id::text, name, hostname, platform, app_version, token_hash,
		       last_used_at, revoked_at, created_at, updated_at
		FROM sync_devices
		WHERE token_hash = $1
	`, tokenHash))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SyncDevice{}, devices.ErrInvalidToken
		}
		return domain.SyncDevice{}, mapDevicePostgresError(err)
	}
	return device, nil
}

func (r *DeviceRepository) UpdateDeviceLastUsed(ctx context.Context, deviceID domain.ID, lastUsedAt time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sync_devices
		SET last_used_at = $2, updated_at = $2
		WHERE id = $1::uuid
	`, deviceID, lastUsedAt)
	if err != nil {
		return mapDevicePostgresError(err)
	}
	if tag.RowsAffected() == 0 {
		return devices.ErrValidation
	}
	return nil
}

func (r *DeviceRepository) ListDevicesByUser(ctx context.Context, userID domain.ID) ([]domain.SyncDevice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, user_id::text, name, hostname, platform, app_version, token_hash,
		       last_used_at, revoked_at, created_at, updated_at
		FROM sync_devices
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC, id
	`, userID)
	if err != nil {
		return nil, mapDevicePostgresError(err)
	}
	defer rows.Close()
	return scanDevices(rows)
}

func (r *DeviceRepository) ListAllDevices(ctx context.Context) ([]domain.SyncDevice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, user_id::text, name, hostname, platform, app_version, token_hash,
		       last_used_at, revoked_at, created_at, updated_at
		FROM sync_devices
		ORDER BY created_at DESC, id
	`)
	if err != nil {
		return nil, mapDevicePostgresError(err)
	}
	defer rows.Close()
	return scanDevices(rows)
}

func (r *DeviceRepository) FindDeviceByID(ctx context.Context, deviceID domain.ID) (domain.SyncDevice, error) {
	device, err := scanDevice(r.db.QueryRow(ctx, `
		SELECT id::text, user_id::text, name, hostname, platform, app_version, token_hash,
		       last_used_at, revoked_at, created_at, updated_at
		FROM sync_devices
		WHERE id = $1::uuid
	`, deviceID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SyncDevice{}, devices.ErrValidation
		}
		return domain.SyncDevice{}, mapDevicePostgresError(err)
	}
	return device, nil
}

func (r *DeviceRepository) RevokeDevice(ctx context.Context, deviceID domain.ID, revokedAt time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sync_devices
		SET revoked_at = COALESCE(revoked_at, $2), updated_at = $2
		WHERE id = $1::uuid
	`, deviceID, revokedAt)
	if err != nil {
		return mapDevicePostgresError(err)
	}
	if tag.RowsAffected() == 0 {
		return devices.ErrValidation
	}
	return nil
}

type deviceRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanDevices(rows deviceRows) ([]domain.SyncDevice, error) {
	var result []domain.SyncDevice
	for rows.Next() {
		device, err := scanDevice(rows)
		if err != nil {
			return nil, mapDevicePostgresError(err)
		}
		result = append(result, device)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDevicePostgresError(err)
	}
	return result, nil
}

func scanDevice(row rowScanner) (domain.SyncDevice, error) {
	var device domain.SyncDevice
	var lastUsedAt pgtype.Timestamptz
	var revokedAt pgtype.Timestamptz
	if err := row.Scan(
		&device.ID,
		&device.UserID,
		&device.Name,
		&device.Hostname,
		&device.Platform,
		&device.AppVersion,
		&device.TokenHash,
		&lastUsedAt,
		&revokedAt,
		&device.CreatedAt,
		&device.UpdatedAt,
	); err != nil {
		return domain.SyncDevice{}, err
	}
	if lastUsedAt.Valid {
		value := lastUsedAt.Time
		device.LastUsedAt = &value
	}
	if revokedAt.Valid {
		value := revokedAt.Time
		device.RevokedAt = &value
	}
	return device, nil
}

func scanPairingCode(row rowScanner) (domain.DevicePairingCode, error) {
	var code domain.DevicePairingCode
	var consumedAt pgtype.Timestamptz
	var consumedDeviceID pgtype.Text
	if err := row.Scan(
		&code.ID,
		&code.UserID,
		&code.CodeHash,
		&code.CreatedAt,
		&code.ExpiresAt,
		&consumedAt,
		&consumedDeviceID,
	); err != nil {
		return domain.DevicePairingCode{}, err
	}
	if consumedAt.Valid {
		value := consumedAt.Time
		code.ConsumedAt = &value
	}
	if consumedDeviceID.Valid {
		value := domain.ID(consumedDeviceID.String)
		code.ConsumedDeviceID = &value
	}
	return code, nil
}

func preparePairingCodeForWrite(code domain.DevicePairingCode) domain.DevicePairingCode {
	if code.ID == "" {
		code.ID = domain.ID(newUUID())
	}
	now := time.Now().UTC()
	if code.CreatedAt.IsZero() {
		code.CreatedAt = now
	}
	if code.ExpiresAt.IsZero() {
		code.ExpiresAt = code.CreatedAt.Add(devices.DefaultPairingCodeLifetime)
	}
	return code
}

func prepareDeviceForWrite(device domain.SyncDevice) domain.SyncDevice {
	if device.ID == "" {
		device.ID = domain.ID(newUUID())
	}
	device.Name = strings.TrimSpace(device.Name)
	device.Hostname = strings.TrimSpace(device.Hostname)
	device.Platform = strings.TrimSpace(device.Platform)
	device.AppVersion = strings.TrimSpace(device.AppVersion)
	now := time.Now().UTC()
	if device.CreatedAt.IsZero() {
		device.CreatedAt = now
	}
	if device.UpdatedAt.IsZero() {
		device.UpdatedAt = device.CreatedAt
	}
	return device
}

func mapDevicePostgresError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return devices.ErrValidation
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23503", "23514", "22P02":
			return devices.ErrValidation
		}
	}
	return err
}
