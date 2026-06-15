package users

import (
	"context"

	"salesdeal/server/internal/domain"
)

type SessionManager interface {
	RevokeUserSessions(ctx context.Context, userID domain.ID) error
}
