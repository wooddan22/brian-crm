//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
	storagepostgres "salesdeal/server/internal/storage/postgres"
	"salesdeal/server/internal/users"
)

func TestCommunicationRepositoryCreatePersistsOwnedCommunicationConversationAndMetadata(t *testing.T) {
	userRepo, pool := newPostgresRepository(t)
	repo := storagepostgres.NewCommunicationRepository(pool)
	ctx := context.Background()
	now := fixedIntegrationTime()
	owner, err := userRepo.CreateUser(ctx, integrationUser("Owner", "owner@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	occurredAt := now.Add(2 * time.Hour)

	created, conversation, err := repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: testCommunication("msg-1", occurredAt),
		Conversation:  testConversation("11111111-1111-4111-8111-111111111111", owner.ID, occurredAt),
	})
	if err != nil {
		t.Fatalf("CreateWithConversation() error = %v", err)
	}
	if created.ID == "" || created.UserID != owner.ID || created.OrganizationID != nil {
		t.Fatalf("created communication ownership = %#v, want token-derived user and nil organization", created)
	}
	if created.ProcessingStatus != domain.CommunicationProcessingPending {
		t.Fatalf("processing status = %q, want pending", created.ProcessingStatus)
	}
	if created.ConversationID == "" || created.ConversationID != conversation.ID {
		t.Fatalf("conversation id = %q, returned conversation id = %q", created.ConversationID, conversation.ID)
	}
	if conversation.UserID != owner.ID || conversation.OrganizationID != nil {
		t.Fatalf("conversation ownership = %#v, want token-derived user and nil organization", conversation)
	}
	if !created.OccurredAt.Equal(occurredAt) ||
		created.SourceOccurredAt != "2026-01-02T05:04:05-07:00" ||
		created.SourceTimezone != "America/Denver" ||
		created.TimestampConfidence != domain.TimestampConfidenceExact ||
		created.SourceKind != domain.CommunicationSourceKindEmail ||
		created.Direction != domain.CommunicationDirectionInbound {
		t.Fatalf("timestamp/source metadata = %#v", created)
	}

	var organizationIDIsNull bool
	if err := pool.QueryRow(ctx, `
		SELECT organization_id IS NULL
		FROM communications
		WHERE id = $1::uuid
	`, created.ID).Scan(&organizationIDIsNull); err != nil {
		t.Fatalf("read stored organization_id: %v", err)
	}
	if !organizationIDIsNull {
		t.Fatal("stored organization_id is not null, want null")
	}
}

func TestCommunicationRepositoryDuplicateLookupIsUserScopedAndImmutable(t *testing.T) {
	userRepo, pool := newPostgresRepository(t)
	repo := storagepostgres.NewCommunicationRepository(pool)
	ctx := context.Background()
	now := fixedIntegrationTime()
	owner, err := userRepo.CreateUser(ctx, integrationUser("Owner", "owner@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	other, err := userRepo.CreateUser(ctx, integrationUser("Other", "other@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}
	occurredAt := now.Add(time.Hour)
	created, conversation, err := repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: testCommunication("msg-dup", occurredAt),
		Conversation:  testConversation("22222222-2222-4222-8222-222222222222", owner.ID, occurredAt),
	})
	if err != nil {
		t.Fatalf("CreateWithConversation() error = %v", err)
	}

	duplicate, err := repo.FindDuplicate(ctx, owner.ID, created.SourceSystem, created.SourceAccount, created.SourceMessageID)
	if err != nil {
		t.Fatalf("FindDuplicate() error = %v", err)
	}
	if duplicate.CommunicationID != created.ID || duplicate.ConversationID != conversation.ID {
		t.Fatalf("duplicate = %#v, want communication %q conversation %q", duplicate, created.ID, conversation.ID)
	}
	_, err = repo.FindDuplicate(ctx, other.ID, created.SourceSystem, created.SourceAccount, created.SourceMessageID)
	if !errors.Is(err, users.ErrNotFound) {
		t.Fatalf("FindDuplicate(other user) error = %v, want %v", err, users.ErrNotFound)
	}

	mutated := testCommunication("msg-dup", occurredAt.Add(24*time.Hour))
	mutated.Subject = "Mutated"
	mutated.BodyText = "changed"
	_, _, err = repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: mutated,
		Conversation:  testConversation("33333333-3333-4333-8333-333333333333", owner.ID, mutated.OccurredAt),
	})
	if err == nil {
		t.Fatal("CreateWithConversation(duplicate) error = nil, want duplicate constraint error")
	}
	var subject string
	if err := pool.QueryRow(ctx, `SELECT subject FROM communications WHERE id = $1::uuid`, created.ID).Scan(&subject); err != nil {
		t.Fatalf("read duplicate subject: %v", err)
	}
	if subject != "Quarterly Review" {
		t.Fatalf("subject after duplicate insert = %q, want original immutable subject", subject)
	}
}

func TestCommunicationRepositoryConversationAggregateUpdatesAtomically(t *testing.T) {
	userRepo, pool := newPostgresRepository(t)
	repo := storagepostgres.NewCommunicationRepository(pool)
	ctx := context.Background()
	now := fixedIntegrationTime()
	owner, err := userRepo.CreateUser(ctx, integrationUser("Owner", "owner@example.com", domain.UserRoleUser, true, now))
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	firstAt := now.Add(time.Hour)
	secondAt := now.Add(3 * time.Hour)
	conversation := testConversation("44444444-4444-4444-8444-444444444444", owner.ID, firstAt)

	first, createdConversation, err := repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: testCommunication("msg-first", firstAt),
		Conversation:  conversation,
	})
	if err != nil {
		t.Fatalf("create first communication: %v", err)
	}
	second := testCommunication("msg-second", secondAt)
	second.ConversationID = createdConversation.ID
	second.ParticipantHandles = []string{"alice@example.com", "bob@example.com", "carol@example.com"}
	_, updatedConversation, err := repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: second,
		Conversation: domain.Conversation{
			ID:                 createdConversation.ID,
			UserID:             owner.ID,
			ParticipantHandles: []string{"alice@example.com", "bob@example.com", "carol@example.com"},
			LastMessageAt:      secondAt,
			UpdatedAt:          secondAt.Add(time.Minute),
		},
	})
	if err != nil {
		t.Fatalf("create second communication: %v", err)
	}
	if updatedConversation.MessageCount != 2 ||
		!updatedConversation.FirstMessageAt.Equal(firstAt) ||
		!updatedConversation.LastMessageAt.Equal(secondAt) ||
		!updatedConversation.UpdatedAt.After(createdConversation.UpdatedAt) {
		t.Fatalf("updated conversation aggregate = %#v", updatedConversation)
	}
	if len(updatedConversation.ParticipantHandles) != 3 {
		t.Fatalf("participant handles = %#v, want merged participant summary", updatedConversation.ParticipantHandles)
	}

	_, _, err = repo.CreateWithConversation(ctx, owner.ID, storagepostgres.CreateCommunicationInput{
		Communication: testCommunication("msg-rollback", secondAt.Add(time.Hour)),
		Conversation: domain.Conversation{
			ID:                 createdConversation.ID,
			UserID:             owner.ID,
			ParticipantHandles: []string{"rolled-back@example.com"},
			LastMessageAt:      secondAt.Add(time.Hour),
			UpdatedAt:          secondAt.Add(2 * time.Hour),
		},
		FailAfterInsert: true,
	})
	if err == nil {
		t.Fatal("CreateWithConversation(FailAfterInsert) error = nil, want rollback error")
	}
	var rolledBackCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM communications WHERE source_message_id = 'msg-rollback'`).Scan(&rolledBackCount); err != nil {
		t.Fatalf("count rolled back communication: %v", err)
	}
	if rolledBackCount != 0 {
		t.Fatalf("rolled back communication count = %d, want 0", rolledBackCount)
	}
	refetched, err := repo.FindDuplicate(ctx, owner.ID, first.SourceSystem, first.SourceAccount, first.SourceMessageID)
	if err != nil {
		t.Fatalf("FindDuplicate(first) error = %v", err)
	}
	if refetched.ConversationID != createdConversation.ID {
		t.Fatalf("conversation id after rollback = %q, want %q", refetched.ConversationID, createdConversation.ID)
	}
	var messageCount int
	if err := pool.QueryRow(ctx, `SELECT message_count FROM conversations WHERE id = $1::uuid`, createdConversation.ID).Scan(&messageCount); err != nil {
		t.Fatalf("read message count: %v", err)
	}
	if messageCount != 2 {
		t.Fatalf("message_count after rollback = %d, want 2", messageCount)
	}
}

func TestUserRepositoryPersistsDefaultTimezone(t *testing.T) {
	repo, _ := newPostgresRepository(t)
	ctx := context.Background()
	now := fixedIntegrationTime()

	created, err := repo.CreateUser(ctx, domain.User{
		Email:           "tz@example.com",
		Name:            "Timezone User",
		Role:            domain.UserRoleUser,
		Active:          true,
		DefaultTimezone: "America/Denver",
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if created.DefaultTimezone != "America/Denver" {
		t.Fatalf("created default timezone = %q, want America/Denver", created.DefaultTimezone)
	}
	created.Name = "Updated"
	updated, err := repo.UpdateUser(ctx, created)
	if err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if updated.DefaultTimezone != "America/Denver" {
		t.Fatalf("updated default timezone = %q, want preserved timezone", updated.DefaultTimezone)
	}
}

func testCommunication(sourceMessageID string, occurredAt time.Time) domain.Communication {
	return domain.Communication{
		SourceSystem:        "apple_mail",
		SourceAccount:       "owner@example.com",
		SourceMailbox:       "INBOX",
		SourceMessageID:     sourceMessageID,
		SourceThreadID:      "thread-1",
		SourceKind:          domain.CommunicationSourceKindEmail,
		Direction:           domain.CommunicationDirectionInbound,
		Subject:             "Quarterly Review",
		From:                domain.MessageAddress{Email: "alice@example.com", DisplayName: "Alice"},
		To:                  []domain.MessageAddress{{Email: "bob@example.com", DisplayName: "Bob"}},
		BodyText:            "body",
		RawHeaders:          map[string]string{"Message-ID": "<" + sourceMessageID + "@example.com>"},
		OccurredAt:          occurredAt,
		SourceOccurredAt:    "2026-01-02T05:04:05-07:00",
		SourceTimezone:      "America/Denver",
		TimestampConfidence: domain.TimestampConfidenceExact,
		ParticipantHandles:  []string{"alice@example.com", "bob@example.com"},
		CreatedAt:           occurredAt,
		UpdatedAt:           occurredAt,
	}
}

func testConversation(id domain.ID, owner domain.ID, occurredAt time.Time) domain.Conversation {
	return domain.Conversation{
		ID:                 id,
		UserID:             owner,
		SourceSystem:       "apple_mail",
		SourceAccount:      "owner@example.com",
		SourceKind:         domain.CommunicationSourceKindEmail,
		SourceThreadID:     "thread-1",
		NormalizedSubject:  "quarterly review",
		HeaderMessageIDs:   []string{"msg-1@example.com"},
		ParticipantHandles: []string{"alice@example.com", "bob@example.com"},
		FirstMessageAt:     occurredAt,
		LastMessageAt:      occurredAt,
		MessageCount:       1,
		CreatedAt:          occurredAt,
		UpdatedAt:          occurredAt,
	}
}
