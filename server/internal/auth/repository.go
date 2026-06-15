package auth

import (
	"context"
	"time"

	"salesdeal/server/internal/domain"
)

type Repository interface {
	FindUserByCognitoSub(ctx context.Context, sub string) (domain.User, error)
	FindUserByEmail(ctx context.Context, email string) (domain.User, error)
	FindInvitationByTokenHash(ctx context.Context, tokenHash string) (domain.Invitation, error)
	AcceptInvitationWithCognito(ctx context.Context, invite domain.Invitation, user domain.User) (domain.User, error)
	CountActiveSuperAdmins(ctx context.Context) (int, error)
	BootstrapSuperAdminIfNone(ctx context.Context, claims Claims, now time.Time) (domain.User, error)
}
