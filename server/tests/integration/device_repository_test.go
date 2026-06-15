//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
	storagepostgres "salesdeal/server/internal/storage/postgres"
)

func TestDeviceRepositoryPairingCodeSingleUseExchange(t *testing.T) {
	userRepo, pool := newPostgresRepository(t)
	deviceRepo := storagepostgres.NewDeviceRepository(pool)
	ctx := context.Background()
	now := fixedIntegrationTime()
	user, err := userRepo.CreateUser(ctx, integrationUser("User", "user@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if _, err := deviceRepo.CreatePairingCode(ctx, domain.DevicePairingCode{UserID: user.ID, CodeHash: "hash:pair", CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute)}); err != nil {
		t.Fatalf("CreatePairingCode() error = %v", err)
	}

	device, err := deviceRepo.ConsumePairingCodeAndCreateDevice(ctx, "hash:pair", now.Add(time.Minute), domain.SyncDevice{Name: "MacBook", TokenHash: "hash:token", CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatalf("ConsumePairingCodeAndCreateDevice() error = %v", err)
	}
	if device.ID == "" || device.UserID != user.ID || device.TokenHash != "hash:token" {
		t.Fatalf("device = %#v, want created device owned by pairing user", device)
	}
	_, err = deviceRepo.ConsumePairingCodeAndCreateDevice(ctx, "hash:pair", now.Add(2*time.Minute), domain.SyncDevice{TokenHash: "hash:other"})
	if !errors.Is(err, devices.ErrInvalidPairingCode) {
		t.Fatalf("reuse ConsumePairingCodeAndCreateDevice() error = %v, want %v", err, devices.ErrInvalidPairingCode)
	}
}

func TestDeviceRepositoryTokenHashLookupAndRevokedTokenDenial(t *testing.T) {
	userRepo, pool := newPostgresRepository(t)
	deviceRepo := storagepostgres.NewDeviceRepository(pool)
	ctx := context.Background()
	now := fixedIntegrationTime()
	user, err := userRepo.CreateUser(ctx, integrationUser("User", "user@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if _, err := deviceRepo.CreatePairingCode(ctx, domain.DevicePairingCode{UserID: user.ID, CodeHash: "hash:pair", CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute)}); err != nil {
		t.Fatalf("CreatePairingCode() error = %v", err)
	}
	if _, err := deviceRepo.ConsumePairingCodeAndCreateDevice(ctx, "hash:pair", now.Add(time.Minute), domain.SyncDevice{TokenHash: "hash:raw-token", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("ConsumePairingCodeAndCreateDevice() error = %v", err)
	}

	service := devices.NewService(deviceRepo, staticIntegrationGenerator{}, staticIntegrationHasher{}, staticIntegrationClock{now: now.Add(2 * time.Minute)}, 0)
	device, err := service.AuthenticateDeviceToken(ctx, "raw-token")
	if err != nil {
		t.Fatalf("AuthenticateDeviceToken() error = %v", err)
	}
	if device.UserID != user.ID {
		t.Fatalf("device user = %q, want %q", device.UserID, user.ID)
	}
	if err := deviceRepo.RevokeDevice(ctx, device.ID, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("RevokeDevice() error = %v", err)
	}
	_, err = service.AuthenticateDeviceToken(ctx, "raw-token")
	if !errors.Is(err, devices.ErrRevokedToken) {
		t.Fatalf("AuthenticateDeviceToken(revoked) error = %v, want %v", err, devices.ErrRevokedToken)
	}
}

type staticIntegrationGenerator struct{}

func (staticIntegrationGenerator) GenerateToken() (string, error) {
	return "generated-token", nil
}

type staticIntegrationHasher struct{}

func (staticIntegrationHasher) HashToken(raw string) (string, error) {
	return "hash:" + raw, nil
}

type staticIntegrationClock struct {
	now time.Time
}

func (c staticIntegrationClock) Now() time.Time {
	return c.now
}
