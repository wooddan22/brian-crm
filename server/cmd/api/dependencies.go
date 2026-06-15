package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"salesdeal/server/internal/auth"
	"salesdeal/server/internal/config"
	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/httpapi"
	"salesdeal/server/internal/ingestion"
	"salesdeal/server/internal/storage/postgres"
	"salesdeal/server/internal/users"
)

func initialDependencies() httpapi.Dependencies {
	return httpapi.Dependencies{
		UserService: unavailableUserService{},
		Auth:        failClosedAuthenticator{},
	}
}

func databaseDependencies(ctx context.Context, cfg config.Config, db *pgxpool.Pool) (httpapi.Dependencies, error) {
	userRepository := postgres.NewUserRepository(db)
	deps := httpapi.Dependencies{
		UserService: users.NewService(userRepository, disabledMailer{}, noopSessionManager{}, users.SystemClock{}),
	}

	deviceTokenHasher, err := devices.NewHMACTokenHasher(strings.TrimSpace(os.Getenv("DEVICE_TOKEN_HASH_SECRET")))
	if err != nil {
		return httpapi.Dependencies{}, fmt.Errorf("DEVICE_TOKEN_HASH_SECRET must be set when DATABASE_URL is configured")
	}
	deviceRepository := postgres.NewDeviceRepository(db)
	deviceService := devices.NewService(deviceRepository, devices.NewRandomTokenGenerator(32), deviceTokenHasher, devices.SystemClock{}, 0)
	deps.DeviceService = deviceService
	deps.DeviceAuth = httpapi.NewDeviceBearerAuthenticator(deviceService)

	communicationRepository := postgres.NewCommunicationRepository(db)
	deps.IngestionService = ingestion.NewService(ingestion.ServiceDependencies{
		Repository:       postgresCommunicationRepository{repository: communicationRepository},
		Conversations:    commandConversationService{idGenerator: newDomainID, clock: devices.SystemClock{}},
		UserTimezones:    postgresUserTimezoneLookup{repository: userRepository},
		Clock:            devices.SystemClock{},
		IDGenerator:      newDomainID,
		FallbackTimezone: "UTC",
	})

	if err := cfg.ValidateAuth(); err != nil {
		return httpapi.Dependencies{}, fmt.Errorf("auth config: %w (set COGNITO_ISSUER, COGNITO_CLIENT_ID, and BOOTSTRAP_SUPER_ADMIN_EMAIL)", err)
	}
	verifier, err := auth.NewJWKSVerifier(ctx, cfg.CognitoIssuer)
	if err != nil {
		return httpapi.Dependencies{}, fmt.Errorf("fetch Cognito JWKS: %w", err)
	}
	validator := auth.NewCognitoValidator(cfg.CognitoIssuer, cfg.CognitoClientID, verifier, time.Now)
	authService := auth.NewService(validator, userRepository, cfg.BootstrapSuperAdminEmail, time.Now)
	deps.Auth = httpapi.NewHumanBearerAuthenticator(authService)
	deps.InviteAuthService = authService
	return deps, nil
}

type failClosedAuthenticator struct{}

func (failClosedAuthenticator) Actor(_ *http.Request) (domain.User, error) {
	return domain.User{}, users.ErrUnauthorized
}

type disabledMailer struct{}

func (disabledMailer) SendInvite(_ context.Context, _ domain.Invitation) error {
	return users.ErrNotImplemented
}

type noopSessionManager struct{}

func (noopSessionManager) RevokeUserSessions(_ context.Context, _ domain.ID) error {
	return nil
}

type unavailableUserService struct{}

func (unavailableUserService) ListUsers(context.Context, domain.User) ([]domain.User, error) {
	return nil, users.ErrNotImplemented
}

func (unavailableUserService) CreateUser(context.Context, domain.User, users.CreateUserInput) (domain.User, error) {
	return domain.User{}, users.ErrNotImplemented
}

func (unavailableUserService) InviteUser(context.Context, domain.User, users.InviteUserInput) (domain.Invitation, error) {
	return domain.Invitation{}, users.ErrNotImplemented
}

func (unavailableUserService) ResendInvite(context.Context, domain.User, domain.ID) (domain.Invitation, error) {
	return domain.Invitation{}, users.ErrNotImplemented
}

func (unavailableUserService) RevokeInvite(context.Context, domain.User, domain.ID) error {
	return users.ErrNotImplemented
}

func (unavailableUserService) AcceptInvite(context.Context, string, users.AcceptInviteInput) (domain.User, error) {
	return domain.User{}, users.ErrNotImplemented
}

func (unavailableUserService) UpdateUser(context.Context, domain.User, domain.ID, users.UpdateUserInput) (domain.User, error) {
	return domain.User{}, users.ErrNotImplemented
}

func (unavailableUserService) UpdateOwnProfile(context.Context, domain.User, users.UpdateOwnProfileInput) (domain.User, error) {
	return domain.User{}, users.ErrNotImplemented
}

func (unavailableUserService) DeleteUser(context.Context, domain.User, domain.ID) error {
	return users.ErrNotImplemented
}

type postgresCommunicationRepository struct {
	repository *postgres.CommunicationRepository
}

func (r postgresCommunicationRepository) FindDuplicate(ctx context.Context, owner domain.ID, sourceSystem string, sourceAccount string, sourceMessageID string) (ingestion.DuplicateCommunication, error) {
	duplicate, err := r.repository.FindDuplicate(ctx, owner, sourceSystem, sourceAccount, sourceMessageID)
	if err != nil {
		return ingestion.DuplicateCommunication{}, err
	}
	return ingestion.DuplicateCommunication{
		CommunicationID: duplicate.CommunicationID,
		ConversationID:  duplicate.ConversationID,
	}, nil
}

func (r postgresCommunicationRepository) CreateWithConversation(ctx context.Context, owner domain.ID, communication domain.Communication, conversation domain.Conversation) (domain.Communication, domain.Conversation, error) {
	return r.repository.CreateWithConversation(ctx, owner, postgres.CreateCommunicationInput{
		Communication: communication,
		Conversation:  conversation,
	})
}

type postgresUserTimezoneLookup struct {
	repository *postgres.UserRepository
}

func (l postgresUserTimezoneLookup) DefaultTimezone(ctx context.Context, owner domain.ID) (string, error) {
	user, err := l.repository.FindUserByID(ctx, owner)
	if err != nil {
		return "", err
	}
	return user.DefaultTimezone, nil
}

type commandConversationService struct {
	idGenerator func() domain.ID
	clock       ingestion.Clock
}

func (s commandConversationService) ResolveConversation(_ context.Context, owner domain.ID, msg ingestion.ValidMessage) (domain.Conversation, error) {
	now := time.Now().UTC()
	if s.clock != nil {
		now = s.clock.Now().UTC()
	}
	occurredAt := msg.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = now
	}
	return domain.Conversation{
		ID:                 s.nextID(),
		UserID:             owner,
		SourceSystem:       msg.SourceSystem,
		SourceAccount:      msg.SourceAccount,
		SourceKind:         msg.SourceKind,
		SourceThreadID:     msg.SourceThreadID,
		SourceChatID:       msg.SourceChatID,
		NormalizedSubject:  ingestion.NormalizeEmailSubject(msg.Subject),
		ParticipantHandles: ingestion.NormalizeParticipantHandles(msg.ParticipantHandles),
		FirstMessageAt:     occurredAt,
		LastMessageAt:      occurredAt,
		CreatedAt:          now,
		UpdatedAt:          now,
	}, nil
}

func (s commandConversationService) nextID() domain.ID {
	if s.idGenerator == nil {
		return newDomainID()
	}
	return s.idGenerator()
}

func newDomainID() domain.ID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return domain.ID(time.Now().UTC().Format("20060102150405.000000000"))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return domain.ID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
