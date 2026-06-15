package devices

import (
	"context"
	"time"

	"salesdeal/server/internal/domain"
)

type Repository interface {
	CreatePairingCode(ctx context.Context, code domain.DevicePairingCode) (domain.DevicePairingCode, error)
	FindPairingCodeByCodeHash(ctx context.Context, codeHash string) (domain.DevicePairingCode, error)
	ConsumePairingCodeAndCreateDevice(ctx context.Context, codeHash string, now time.Time, device domain.SyncDevice) (domain.SyncDevice, error)
	FindDeviceByTokenHash(ctx context.Context, tokenHash string) (domain.SyncDevice, error)
	UpdateDeviceLastUsed(ctx context.Context, deviceID domain.ID, lastUsedAt time.Time) error
	ListDevicesByUser(ctx context.Context, userID domain.ID) ([]domain.SyncDevice, error)
	ListAllDevices(ctx context.Context) ([]domain.SyncDevice, error)
	FindDeviceByID(ctx context.Context, deviceID domain.ID) (domain.SyncDevice, error)
	RevokeDevice(ctx context.Context, deviceID domain.ID, revokedAt time.Time) error
}
