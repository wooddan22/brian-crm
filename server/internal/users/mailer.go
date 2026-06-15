package users

import (
	"context"

	"salesdeal/server/internal/domain"
)

type Mailer interface {
	SendInvite(ctx context.Context, invite domain.Invitation) error
}
