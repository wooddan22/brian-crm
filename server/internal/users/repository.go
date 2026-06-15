package users

import (
	"context"

	"salesdeal/server/internal/domain"
)

type Repository interface {
	ListUsers(ctx context.Context) ([]domain.User, error)
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	FindUserByID(ctx context.Context, id domain.ID) (domain.User, error)
	FindUserByEmail(ctx context.Context, email string) (domain.User, error)
	UpdateUser(ctx context.Context, user domain.User) (domain.User, error)
	DeleteUser(ctx context.Context, id domain.ID) error
	CountActiveSuperAdmins(ctx context.Context) (int, error)
	CreateInvitation(ctx context.Context, invite domain.Invitation) (domain.Invitation, error)
	FindInvitationByID(ctx context.Context, id domain.ID) (domain.Invitation, error)
	FindInvitationByTokenHash(ctx context.Context, tokenHash string) (domain.Invitation, error)
	FindPendingInvitationByEmail(ctx context.Context, email string) (domain.Invitation, error)
	UpdateInvitation(ctx context.Context, invite domain.Invitation) (domain.Invitation, error)
	AcceptInvitation(ctx context.Context, invite domain.Invitation, user domain.User) (domain.User, error)
}
