package devices

import (
	"context"
	"errors"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
)

const DefaultPairingCodeLifetime = 10 * time.Minute

type CreatePairingCodeInput struct{}

type DeviceMetadata struct {
	Name       string
	Hostname   string
	Platform   string
	AppVersion string
}

type ExchangeResult struct {
	Device domain.SyncDevice
	Token  string
}

type Service struct {
	repository Repository
	generator  TokenGenerator
	hasher     TokenHasher
	clock      Clock
	lifetime   time.Duration
}

func NewService(repository Repository, generator TokenGenerator, hasher TokenHasher, clock Clock, lifetime time.Duration) *Service {
	if generator == nil {
		generator = NotImplementedTokenGenerator{}
	}
	if hasher == nil {
		hasher = NotImplementedTokenHasher{}
	}
	if clock == nil {
		clock = SystemClock{}
	}
	if lifetime <= 0 {
		lifetime = DefaultPairingCodeLifetime
	}
	return &Service{repository: repository, generator: generator, hasher: hasher, clock: clock, lifetime: lifetime}
}

func (s *Service) CreatePairingCode(ctx context.Context, actor domain.User, input CreatePairingCodeInput) (domain.DevicePairingCode, error) {
	if err := requireActiveLinkedUser(actor); err != nil {
		return domain.DevicePairingCode{}, err
	}
	if s.repository == nil {
		return domain.DevicePairingCode{}, ErrNotImplemented
	}
	rawCode, err := s.generator.GenerateToken()
	if err != nil {
		return domain.DevicePairingCode{}, err
	}
	codeHash, err := s.hasher.HashToken(rawCode)
	if err != nil {
		return domain.DevicePairingCode{}, err
	}
	now := s.clock.Now()
	pairingCode, err := s.repository.CreatePairingCode(ctx, domain.DevicePairingCode{
		UserID:    actor.ID,
		CodeHash:  codeHash,
		CreatedAt: now,
		ExpiresAt: now.Add(s.lifetime),
	})
	if err != nil {
		return domain.DevicePairingCode{}, err
	}
	pairingCode.Code = rawCode
	pairingCode.CodeHash = codeHash
	return pairingCode, nil
}

func (s *Service) ExchangePairingCode(ctx context.Context, code string, metadata DeviceMetadata) (ExchangeResult, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return ExchangeResult{}, ErrInvalidPairingCode
	}
	if s.repository == nil {
		return ExchangeResult{}, ErrNotImplemented
	}
	codeHash, err := s.hasher.HashToken(code)
	if err != nil {
		return ExchangeResult{}, err
	}
	pairingCode, err := s.repository.FindPairingCodeByCodeHash(ctx, codeHash)
	if err != nil {
		return ExchangeResult{}, err
	}
	now := s.clock.Now()
	if pairingCode.ConsumedAt != nil {
		return ExchangeResult{}, ErrInvalidPairingCode
	}
	if !now.Before(pairingCode.ExpiresAt) {
		return ExchangeResult{}, ErrExpiredPairingCode
	}
	rawToken, err := s.generator.GenerateToken()
	if err != nil {
		return ExchangeResult{}, err
	}
	tokenHash, err := s.hasher.HashToken(rawToken)
	if err != nil {
		return ExchangeResult{}, err
	}
	device, err := s.repository.ConsumePairingCodeAndCreateDevice(ctx, codeHash, now, domain.SyncDevice{
		UserID:     pairingCode.UserID,
		Name:       strings.TrimSpace(metadata.Name),
		Hostname:   strings.TrimSpace(metadata.Hostname),
		Platform:   strings.TrimSpace(metadata.Platform),
		AppVersion: strings.TrimSpace(metadata.AppVersion),
		TokenHash:  tokenHash,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		return ExchangeResult{}, err
	}
	return ExchangeResult{Device: device, Token: rawToken}, nil
}

func (s *Service) AuthenticateDeviceToken(ctx context.Context, rawToken string) (domain.SyncDevice, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return domain.SyncDevice{}, ErrInvalidToken
	}
	if s.repository == nil {
		return domain.SyncDevice{}, ErrNotImplemented
	}
	tokenHash, err := s.hasher.HashToken(rawToken)
	if err != nil {
		return domain.SyncDevice{}, err
	}
	device, err := s.repository.FindDeviceByTokenHash(ctx, tokenHash)
	if err != nil {
		return domain.SyncDevice{}, err
	}
	if device.Revoked() {
		return domain.SyncDevice{}, ErrRevokedToken
	}
	now := s.clock.Now()
	if err := s.repository.UpdateDeviceLastUsed(ctx, device.ID, now); err != nil {
		return domain.SyncDevice{}, err
	}
	device.LastUsedAt = &now
	device.UpdatedAt = now
	return device, nil
}

// CheckCurrentDevice verifies the authenticated sync device for lightweight
// native-app connection checks without ingesting communications.
func (s *Service) CheckCurrentDevice(ctx context.Context, device domain.SyncDevice) (domain.SyncDevice, error) {
	if strings.TrimSpace(string(device.ID)) == "" || strings.TrimSpace(string(device.UserID)) == "" {
		return domain.SyncDevice{}, ErrInvalidToken
	}
	if device.Revoked() {
		return domain.SyncDevice{}, ErrRevokedToken
	}
	return device, nil
}

func (s *Service) ListOwnDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error) {
	if err := requireActiveLinkedUser(actor); err != nil {
		return nil, err
	}
	if s.repository == nil {
		return nil, ErrNotImplemented
	}
	return s.repository.ListDevicesByUser(ctx, actor.ID)
}

func (s *Service) ListAllDevices(ctx context.Context, actor domain.User) ([]domain.SyncDevice, error) {
	if err := requireActiveSuperAdmin(actor); err != nil {
		return nil, err
	}
	if s.repository == nil {
		return nil, ErrNotImplemented
	}
	return s.repository.ListAllDevices(ctx)
}

func (s *Service) RevokeDevice(ctx context.Context, actor domain.User, deviceID domain.ID) error {
	if strings.TrimSpace(string(deviceID)) == "" {
		return ErrValidation
	}
	if s.repository == nil {
		return ErrNotImplemented
	}
	if isActiveSuperAdmin(actor) {
		return s.repository.RevokeDevice(ctx, deviceID, s.clock.Now())
	}
	if err := requireActiveLinkedUser(actor); err != nil {
		return err
	}
	device, err := s.repository.FindDeviceByID(ctx, deviceID)
	if err != nil {
		return err
	}
	if device.UserID != actor.ID {
		return ErrForbidden
	}
	return s.repository.RevokeDevice(ctx, deviceID, s.clock.Now())
}

// RevokeCurrentDevice revokes the authenticated sync device without requiring
// a human user session.
func (s *Service) RevokeCurrentDevice(ctx context.Context, device domain.SyncDevice) error {
	if strings.TrimSpace(string(device.ID)) == "" {
		return ErrInvalidToken
	}
	if device.Revoked() {
		return ErrRevokedToken
	}
	if s.repository == nil {
		return ErrNotImplemented
	}
	return s.repository.RevokeDevice(ctx, device.ID, s.clock.Now())
}

func requireActiveLinkedUser(actor domain.User) error {
	if actor.ID == "" || !actor.Active || strings.TrimSpace(actor.CognitoSub) == "" {
		return ErrForbidden
	}
	return nil
}

func requireActiveSuperAdmin(actor domain.User) error {
	if !isActiveSuperAdmin(actor) {
		return ErrForbidden
	}
	return nil
}

func isActiveSuperAdmin(actor domain.User) bool {
	return actor.ID != "" && actor.Active && actor.Role == domain.UserRoleSuperAdmin
}

func IsAuthError(err error) bool {
	return errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrRevokedToken)
}
