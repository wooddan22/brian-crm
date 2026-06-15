package ingestion

import (
	"context"
	"reflect"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
)

func TestNormalizeEmailSubject(t *testing.T) {
	tests := []struct {
		name    string
		subject string
		want    string
	}{
		{name: "trims and lowercases", subject: "  Quarterly Update  ", want: "quarterly update"},
		{name: "removes repeated reply and forward prefixes", subject: "Re: Fwd: FW: Quarterly Update", want: "quarterly update"},
		{name: "collapses repeated spaces", subject: "Quarterly    Update", want: "quarterly update"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeEmailSubject(tt.subject); got != tt.want {
				t.Fatalf("NormalizeEmailSubject(%q) = %q, want %q", tt.subject, got, tt.want)
			}
		})
	}
}

func TestEmailGroupingUsesStableThreadWhenSubjectMatches(t *testing.T) {
	owner := domain.ID("user-1")
	existing := emailConversation("conversation-1", owner, "thread-1", "quarterly update", nil, []string{"buyer@example.com", "seller@example.com"})
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	got, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:   "apple_mail",
		SourceAccount:  "mail@example.com",
		SourceKind:     domain.CommunicationSourceKindEmail,
		SourceThreadID: "thread-1",
		Subject:        "Re: Quarterly   Update",
		OccurredAt:     existing.LastMessageAt.Add(time.Hour),
		From:           domain.MessageAddress{Email: "seller@example.com"},
		To:             []domain.MessageAddress{{Email: "buyer@example.com"}},
	})
	if err != nil {
		t.Fatalf("ResolveConversation returned error: %v", err)
	}
	if got.ID != existing.ID {
		t.Fatalf("conversation ID = %q, want existing %q", got.ID, existing.ID)
	}
	if repo.created != 0 {
		t.Fatalf("created conversations = %d, want 0", repo.created)
	}
}

func TestEmailGroupingCreatesNewOnHeaderReferenceWithMaterialSubjectChange(t *testing.T) {
	owner := domain.ID("user-1")
	existing := emailConversation("conversation-1", owner, "thread-1", "quarterly update", []string{"message-1@example.com"}, []string{"buyer@example.com", "seller@example.com"})
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	got, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:  "apple_mail",
		SourceAccount: "mail@example.com",
		SourceKind:    domain.CommunicationSourceKindEmail,
		Subject:       "Renewal terms",
		OccurredAt:    existing.LastMessageAt.Add(time.Hour),
		RawHeaders: map[string]string{
			"In-Reply-To": "<message-1@example.com>",
			"References":  "<message-1@example.com>",
		},
		From: domain.MessageAddress{Email: "seller@example.com"},
		To:   []domain.MessageAddress{{Email: "buyer@example.com"}},
	})
	if err != nil {
		t.Fatalf("ResolveConversation returned error: %v", err)
	}
	if got.ID == existing.ID {
		t.Fatalf("conversation ID = existing %q, want new conversation", got.ID)
	}
	if repo.created != 1 {
		t.Fatalf("created conversations = %d, want 1", repo.created)
	}
}

func TestEmailGroupingHeaderFallbackRequiresConfidentSubjectAndParticipants(t *testing.T) {
	owner := domain.ID("user-1")
	existing := emailConversation("conversation-1", owner, "", "quarterly update", []string{"message-1@example.com"}, []string{"buyer@example.com", "seller@example.com"})
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	confident, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:  "apple_mail",
		SourceAccount: "mail@example.com",
		SourceKind:    domain.CommunicationSourceKindEmail,
		Subject:       "Fwd: Quarterly Update",
		OccurredAt:    existing.LastMessageAt.Add(time.Hour),
		RawHeaders: map[string]string{
			"References": "<unrelated@example.com> <message-1@example.com>",
		},
		From: domain.MessageAddress{Email: "seller@example.com"},
		To:   []domain.MessageAddress{{Email: "buyer@example.com"}},
	})
	if err != nil {
		t.Fatalf("ResolveConversation confident returned error: %v", err)
	}
	if confident.ID != existing.ID {
		t.Fatalf("confident conversation ID = %q, want %q", confident.ID, existing.ID)
	}

	lowConfidence, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:  "apple_mail",
		SourceAccount: "mail@example.com",
		SourceKind:    domain.CommunicationSourceKindEmail,
		Subject:       "Quarterly Update",
		OccurredAt:    existing.LastMessageAt.Add(2 * time.Hour),
		RawHeaders: map[string]string{
			"References": "<message-1@example.com>",
		},
		From: domain.MessageAddress{Email: "third-party@example.com"},
		To:   []domain.MessageAddress{{Email: "buyer@example.com"}},
	})
	if err != nil {
		t.Fatalf("ResolveConversation low confidence returned error: %v", err)
	}
	if lowConfidence.ID == existing.ID {
		t.Fatalf("low-confidence conversation ID = existing %q, want new conversation", lowConfidence.ID)
	}
	if repo.created != 1 {
		t.Fatalf("created conversations = %d, want 1", repo.created)
	}
}

func TestIMessageGroupingUsesSourceChatWithinGap(t *testing.T) {
	owner := domain.ID("user-1")
	existing := imessageConversation("conversation-1", owner, "chat-1", []string{"+15551234567", "+15557654321"}, time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC))
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	got, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:       "imessage",
		SourceAccount:      "me@example.com",
		SourceKind:         domain.CommunicationSourceKindIMessage,
		SourceChatID:       "chat-1",
		ParticipantHandles: []string{"+15550000000"},
		OccurredAt:         existing.LastMessageAt.Add(IMessageConversationGap),
	})
	if err != nil {
		t.Fatalf("ResolveConversation returned error: %v", err)
	}
	if got.ID != existing.ID {
		t.Fatalf("conversation ID = %q, want existing %q", got.ID, existing.ID)
	}
	if repo.created != 0 {
		t.Fatalf("created conversations = %d, want 0", repo.created)
	}
}

func TestIMessageGroupingSplitsSourceChatBeyondGap(t *testing.T) {
	owner := domain.ID("user-1")
	existing := imessageConversation("conversation-1", owner, "chat-1", []string{"+15551234567"}, time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC))
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	got, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:       "imessage",
		SourceAccount:      "me@example.com",
		SourceKind:         domain.CommunicationSourceKindIMessage,
		SourceChatID:       "chat-1",
		ParticipantHandles: []string{"+15551234567"},
		OccurredAt:         existing.LastMessageAt.Add(IMessageConversationGap + time.Nanosecond),
	})
	if err != nil {
		t.Fatalf("ResolveConversation returned error: %v", err)
	}
	if got.ID == existing.ID {
		t.Fatalf("conversation ID = existing %q, want new conversation", got.ID)
	}
	if repo.created != 1 {
		t.Fatalf("created conversations = %d, want 1", repo.created)
	}
}

func TestIMessageGroupingFallsBackToNormalizedParticipantHandles(t *testing.T) {
	owner := domain.ID("user-1")
	existing := imessageConversation("conversation-1", owner, "", []string{"+15551234567", "buyer@example.com"}, time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC))
	repo := newFakeConversationRepository(existing)
	resolver := newTestConversationResolver(repo)

	if got := NormalizeParticipantHandles([]string{" Buyer@Example.com ", "+1 (555) 123-4567"}); !reflect.DeepEqual(got, []string{"+15551234567", "buyer@example.com"}) {
		t.Fatalf("NormalizeParticipantHandles returned %#v", got)
	}

	got, err := resolver.ResolveConversation(context.Background(), owner, ValidMessage{
		SourceSystem:       "imessage",
		SourceAccount:      "me@example.com",
		SourceKind:         domain.CommunicationSourceKindIMessage,
		ParticipantHandles: []string{" Buyer@Example.com ", "+1 (555) 123-4567"},
		OccurredAt:         existing.LastMessageAt.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("ResolveConversation returned error: %v", err)
	}
	if got.ID != existing.ID {
		t.Fatalf("conversation ID = %q, want existing %q", got.ID, existing.ID)
	}
}

func emailConversation(id domain.ID, owner domain.ID, threadID string, normalizedSubject string, headers []string, participants []string) domain.Conversation {
	return domain.Conversation{
		ID:                 id,
		UserID:             owner,
		SourceSystem:       "apple_mail",
		SourceAccount:      "mail@example.com",
		SourceKind:         domain.CommunicationSourceKindEmail,
		SourceThreadID:     threadID,
		NormalizedSubject:  normalizedSubject,
		HeaderMessageIDs:   headers,
		ParticipantHandles: NormalizeParticipantHandles(participants),
		LastMessageAt:      time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
		MessageCount:       1,
	}
}

func imessageConversation(id domain.ID, owner domain.ID, chatID string, participants []string, lastMessageAt time.Time) domain.Conversation {
	return domain.Conversation{
		ID:                 id,
		UserID:             owner,
		SourceSystem:       "imessage",
		SourceAccount:      "me@example.com",
		SourceKind:         domain.CommunicationSourceKindIMessage,
		SourceChatID:       chatID,
		ParticipantHandles: NormalizeParticipantHandles(participants),
		FirstMessageAt:     lastMessageAt.Add(-time.Hour),
		LastMessageAt:      lastMessageAt,
		MessageCount:       1,
	}
}

func newTestConversationResolver(repo *fakeConversationRepository) ConversationResolver {
	next := 0
	return NewConversationResolver(repo, func() domain.ID {
		next++
		return domain.ID("new-conversation-" + string(rune('0'+next)))
	})
}

type fakeConversationRepository struct {
	conversations []domain.Conversation
	created       int
}

func newFakeConversationRepository(conversations ...domain.Conversation) *fakeConversationRepository {
	return &fakeConversationRepository{conversations: conversations}
}

func (r *fakeConversationRepository) ListConversations(ctx context.Context, owner domain.ID, sourceSystem string, sourceAccount string, sourceKind domain.CommunicationSourceKind) ([]domain.Conversation, error) {
	var matches []domain.Conversation
	for _, conversation := range r.conversations {
		if conversation.UserID == owner && conversation.SourceSystem == sourceSystem && conversation.SourceAccount == sourceAccount && conversation.SourceKind == sourceKind {
			matches = append(matches, conversation)
		}
	}
	return matches, nil
}

func (r *fakeConversationRepository) CreateConversation(ctx context.Context, conversation domain.Conversation) (domain.Conversation, error) {
	r.created++
	r.conversations = append(r.conversations, conversation)
	return conversation, nil
}
