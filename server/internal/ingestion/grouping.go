package ingestion

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
)

const IMessageConversationGap = 48 * time.Hour

var ErrGroupingNotImplemented = errors.New("conversation grouping not implemented")
var ErrConversationRepositoryRequired = errors.New("conversation repository is required")

type ConversationRepository interface {
	ListConversations(ctx context.Context, owner domain.ID, sourceSystem string, sourceAccount string, sourceKind domain.CommunicationSourceKind) ([]domain.Conversation, error)
	CreateConversation(ctx context.Context, conversation domain.Conversation) (domain.Conversation, error)
}

type ConversationResolver struct {
	Repository  ConversationRepository
	IDGenerator func() domain.ID
	Clock       Clock
}

func NewConversationResolver(repository ConversationRepository, idGenerator func() domain.ID) ConversationResolver {
	return ConversationResolver{Repository: repository, IDGenerator: idGenerator}
}

func NormalizeEmailSubject(subject string) string {
	normalized := collapseSpaces(strings.ToLower(strings.TrimSpace(subject)))
	for {
		trimmed := strings.TrimSpace(normalized)
		next, ok := strings.CutPrefix(trimmed, "re:")
		if !ok {
			next, ok = strings.CutPrefix(trimmed, "fwd:")
		}
		if !ok {
			next, ok = strings.CutPrefix(trimmed, "fw:")
		}
		if !ok {
			return collapseSpaces(trimmed)
		}
		normalized = collapseSpaces(strings.TrimSpace(next))
	}
}

func NormalizeParticipantHandles(handles []string) []string {
	seen := map[string]struct{}{}
	var normalized []string
	for _, handle := range handles {
		value := strings.ToLower(strings.TrimSpace(handle))
		if value == "" {
			continue
		}
		if !strings.Contains(value, "@") {
			value = normalizePhoneHandle(value)
		}
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	sort.Strings(normalized)
	return normalized
}

func ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error) {
	return domain.Conversation{}, ErrConversationRepositoryRequired
}

func (r ConversationResolver) ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error) {
	if r.Repository == nil {
		return domain.Conversation{}, ErrConversationRepositoryRequired
	}
	switch msg.SourceKind {
	case domain.CommunicationSourceKindEmail:
		return r.resolveEmail(ctx, owner, msg)
	case domain.CommunicationSourceKindIMessage:
		return r.resolveIMessage(ctx, owner, msg)
	default:
		return r.createConversation(ctx, owner, msg)
	}
}

func (r ConversationResolver) resolveEmail(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error) {
	candidates, err := r.Repository.ListConversations(ctx, owner, msg.SourceSystem, msg.SourceAccount, msg.SourceKind)
	if err != nil {
		return domain.Conversation{}, err
	}

	normalizedSubject := NormalizeEmailSubject(msg.Subject)
	participants := emailParticipantHandles(msg)
	if msg.SourceThreadID != "" {
		for _, candidate := range candidates {
			if candidate.SourceThreadID == msg.SourceThreadID && candidate.NormalizedSubject == normalizedSubject {
				return candidate, nil
			}
		}
	}

	headerIDs := emailHeaderIDs(msg.RawHeaders)
	for _, candidate := range candidates {
		if candidate.NormalizedSubject != normalizedSubject {
			continue
		}
		if !stringSlicesIntersect(candidate.HeaderMessageIDs, headerIDs) {
			continue
		}
		if !participantConfidence(candidate.ParticipantHandles, participants) {
			continue
		}
		return candidate, nil
	}

	return r.createConversation(ctx, owner, msg)
}

func (r ConversationResolver) resolveIMessage(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error) {
	candidates, err := r.Repository.ListConversations(ctx, owner, msg.SourceSystem, msg.SourceAccount, msg.SourceKind)
	if err != nil {
		return domain.Conversation{}, err
	}

	if msg.SourceChatID != "" {
		for _, candidate := range candidates {
			if candidate.SourceChatID == msg.SourceChatID && withinIMessageGap(candidate.LastMessageAt, msg.OccurredAt) {
				return candidate, nil
			}
		}
		return r.createConversation(ctx, owner, msg)
	}

	participants := NormalizeParticipantHandles(msg.ParticipantHandles)
	for _, candidate := range candidates {
		if participantSetsEqual(candidate.ParticipantHandles, participants) && withinIMessageGap(candidate.LastMessageAt, msg.OccurredAt) {
			return candidate, nil
		}
	}
	return r.createConversation(ctx, owner, msg)
}

func (r ConversationResolver) createConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error) {
	now := time.Now().UTC()
	if r.Clock != nil {
		now = r.Clock.Now().UTC()
	}
	occurredAt := msg.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = now
	}

	conversation := domain.Conversation{
		ID:                 r.nextID(),
		UserID:             owner,
		SourceSystem:       msg.SourceSystem,
		SourceAccount:      msg.SourceAccount,
		SourceKind:         msg.SourceKind,
		SourceThreadID:     msg.SourceThreadID,
		SourceChatID:       msg.SourceChatID,
		NormalizedSubject:  NormalizeEmailSubject(msg.Subject),
		HeaderMessageIDs:   emailHeaderIDs(msg.RawHeaders),
		ParticipantHandles: conversationParticipants(msg),
		FirstMessageAt:     occurredAt,
		LastMessageAt:      occurredAt,
		MessageCount:       1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	return r.Repository.CreateConversation(ctx, conversation)
}

func (r ConversationResolver) nextID() domain.ID {
	if r.IDGenerator == nil {
		return ""
	}
	return r.IDGenerator()
}

func emailParticipantHandles(msg ValidMessage) []string {
	var handles []string
	if msg.From.Email != "" {
		handles = append(handles, msg.From.Email)
	}
	for _, address := range msg.To {
		handles = append(handles, address.Email)
	}
	for _, address := range msg.CC {
		handles = append(handles, address.Email)
	}
	for _, address := range msg.BCC {
		handles = append(handles, address.Email)
	}
	return NormalizeParticipantHandles(handles)
}

func conversationParticipants(msg ValidMessage) []string {
	if msg.SourceKind == domain.CommunicationSourceKindIMessage {
		return NormalizeParticipantHandles(msg.ParticipantHandles)
	}
	return emailParticipantHandles(msg)
}

func emailHeaderIDs(headers map[string]string) []string {
	seen := map[string]struct{}{}
	var ids []string
	for key, value := range headers {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "message-id", "in-reply-to", "references":
			for _, token := range strings.Fields(value) {
				id := strings.Trim(strings.TrimSpace(token), "<>")
				if id == "" {
					continue
				}
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func participantConfidence(existing []string, incoming []string) bool {
	overlap := 0
	existingSet := stringSet(existing)
	for _, handle := range incoming {
		if _, ok := existingSet[handle]; ok {
			overlap++
		}
	}
	return overlap >= 2 || (overlap == 1 && len(existing) == 1 && len(incoming) == 1)
}

func withinIMessageGap(lastMessageAt time.Time, occurredAt time.Time) bool {
	if lastMessageAt.IsZero() || occurredAt.IsZero() {
		return false
	}
	gap := occurredAt.Sub(lastMessageAt)
	if gap < 0 {
		gap = -gap
	}
	return gap <= IMessageConversationGap
}

func participantSetsEqual(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringSlicesIntersect(a []string, b []string) bool {
	set := stringSet(a)
	for _, value := range b {
		if _, ok := set[value]; ok {
			return true
		}
	}
	return false
}

func stringSet(values []string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, value := range values {
		if value == "" {
			continue
		}
		set[value] = struct{}{}
	}
	return set
}

func normalizePhoneHandle(value string) string {
	var builder strings.Builder
	for i, r := range value {
		if r >= '0' && r <= '9' {
			builder.WriteRune(r)
			continue
		}
		if r == '+' && i == 0 {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func collapseSpaces(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
