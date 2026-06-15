package ingestion

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

var ErrServiceNotImplemented = errors.New("ingestion service not implemented")

type Service interface {
	IngestBatch(ctx context.Context, owner domain.ID, input BatchInput) (BatchResult, error)
}

type DuplicateCommunication struct {
	CommunicationID domain.ID
	ConversationID  domain.ID
}

type CommunicationRepository interface {
	FindDuplicate(ctx context.Context, owner domain.ID, sourceSystem string, sourceAccount string, sourceMessageID string) (DuplicateCommunication, error)
	CreateWithConversation(ctx context.Context, owner domain.ID, communication domain.Communication, conversation domain.Conversation) (domain.Communication, domain.Conversation, error)
}

type ConversationService interface {
	ResolveConversation(ctx context.Context, owner domain.ID, msg ValidMessage) (domain.Conversation, error)
}

type TimestampService interface {
	ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error)
}

type UserTimezoneLookup interface {
	DefaultTimezone(ctx context.Context, owner domain.ID) (string, error)
}

type IDGenerator func() domain.ID

type ServiceDependencies struct {
	Repository       CommunicationRepository
	Conversations    ConversationService
	Timestamps       TimestampService
	UserTimezones    UserTimezoneLookup
	Clock            Clock
	IDGenerator      IDGenerator
	FallbackTimezone string
}

type BatchService struct {
	repository       CommunicationRepository
	conversations    ConversationService
	timestamps       TimestampService
	userTimezones    UserTimezoneLookup
	clock            Clock
	idGenerator      IDGenerator
	fallbackTimezone string
}

func NewService(deps ServiceDependencies) *BatchService {
	if deps.Timestamps == nil {
		deps.Timestamps = defaultTimestampService{}
	}
	if deps.Clock == nil {
		deps.Clock = systemClock{}
	}
	if deps.IDGenerator == nil {
		deps.IDGenerator = defaultIDGenerator
	}
	if deps.FallbackTimezone == "" {
		deps.FallbackTimezone = "UTC"
	}
	return &BatchService{
		repository:       deps.Repository,
		conversations:    deps.Conversations,
		timestamps:       deps.Timestamps,
		userTimezones:    deps.UserTimezones,
		clock:            deps.Clock,
		idGenerator:      deps.IDGenerator,
		fallbackTimezone: deps.FallbackTimezone,
	}
}

func (s *BatchService) IngestBatch(ctx context.Context, owner domain.ID, input BatchInput) (BatchResult, error) {
	if s == nil || s.repository == nil || s.conversations == nil {
		return BatchResult{}, ErrServiceNotImplemented
	}
	userTimezone, err := s.defaultTimezone(ctx, owner)
	if err != nil {
		return BatchResult{}, err
	}

	result := BatchResult{Results: make([]ItemResult, 0, len(input.Messages))}
	inBatch := map[string]DuplicateCommunication{}
	for _, raw := range input.Messages {
		itemResult := ItemResult{ClientMessageID: extractClientMessageID(raw)}

		validationErrors := ValidateMessage(raw)
		if len(validationErrors) > 0 {
			itemResult.Status = ItemStatusInvalid
			itemResult.Errors = validationErrors
			result.Results = append(result.Results, itemResult)
			continue
		}

		message, err := decodeServiceMessage(raw)
		if err != nil {
			itemResult.Status = ItemStatusInvalid
			itemResult.Errors = []ValidationError{{
				Field:   "",
				Code:    "invalid_json",
				Message: "message must be a JSON object",
			}}
			result.Results = append(result.Results, itemResult)
			continue
		}
		itemResult.ClientMessageID = message.ClientMessageID

		resolved, warnings, err := s.timestamps.ResolveTimestamp(TimestampInput{
			SourceTimestamp:     message.SourceTimestamp,
			SourceOccurredAt:    message.SourceOccurredAt,
			SourceTimezone:      message.SourceTimezone,
			BatchTimezone:       input.SourceTimezone,
			UserDefaultTimezone: userTimezone,
			FallbackTimezone:    s.fallbackTimezone,
			Clock:               s.clock,
		})
		if err != nil {
			itemResult.Status = ItemStatusError
			itemResult.Errors = []ValidationError{serviceError("timestamp_error", "timestamp could not be resolved")}
			result.Results = append(result.Results, itemResult)
			continue
		}

		key := message.sourceIdentityKey()
		if duplicate, err := s.repository.FindDuplicate(ctx, owner, message.SourceSystem, message.SourceAccount, message.SourceMessageID); err == nil {
			itemResult.Status = ItemStatusDuplicate
			itemResult.CommunicationID = duplicate.CommunicationID
			itemResult.ConversationID = duplicate.ConversationID
			result.Results = append(result.Results, itemResult)
			continue
		} else if !errors.Is(err, users.ErrNotFound) {
			itemResult.Status = ItemStatusError
			itemResult.Errors = []ValidationError{serviceError("duplicate_lookup_error", "duplicate lookup failed")}
			result.Results = append(result.Results, itemResult)
			continue
		}
		if duplicate, ok := inBatch[key]; ok {
			itemResult.Status = ItemStatusDuplicate
			itemResult.CommunicationID = duplicate.CommunicationID
			itemResult.ConversationID = duplicate.ConversationID
			result.Results = append(result.Results, itemResult)
			continue
		}

		valid := message.validMessage(resolved)
		conversation, err := s.conversations.ResolveConversation(ctx, owner, valid)
		if err != nil {
			itemResult.Status = ItemStatusError
			itemResult.Errors = []ValidationError{serviceError("conversation_error", "conversation could not be resolved")}
			result.Results = append(result.Results, itemResult)
			continue
		}

		communication := message.communication(owner, conversation.ID, resolved, s.nextID())
		created, createdConversation, err := s.repository.CreateWithConversation(ctx, owner, communication, conversation)
		if err != nil {
			if duplicate, duplicateErr := s.repository.FindDuplicate(ctx, owner, message.SourceSystem, message.SourceAccount, message.SourceMessageID); duplicateErr == nil {
				itemResult.Status = ItemStatusDuplicate
				itemResult.CommunicationID = duplicate.CommunicationID
				itemResult.ConversationID = duplicate.ConversationID
				result.Results = append(result.Results, itemResult)
				continue
			}
			itemResult.Status = ItemStatusError
			itemResult.Errors = []ValidationError{serviceError("persistence_error", "message could not be persisted")}
			result.Results = append(result.Results, itemResult)
			continue
		}

		duplicate := DuplicateCommunication{CommunicationID: created.ID, ConversationID: createdConversation.ID}
		inBatch[key] = duplicate
		itemResult.Status = ItemStatusCreated
		itemResult.CommunicationID = created.ID
		itemResult.ConversationID = createdConversation.ID
		itemResult.Warnings = warnings
		result.Results = append(result.Results, itemResult)
	}
	return result, nil
}

type defaultTimestampService struct{}

func (defaultTimestampService) ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error) {
	return ResolveTimestamp(input)
}

func defaultIDGenerator() domain.ID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return domain.ID(time.Now().UTC().Format("20060102150405.000000000"))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return domain.ID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

func (s *BatchService) defaultTimezone(ctx context.Context, owner domain.ID) (string, error) {
	if s.userTimezones == nil {
		return "", nil
	}
	return s.userTimezones.DefaultTimezone(ctx, owner)
}

func (s *BatchService) nextID() domain.ID {
	if s.idGenerator == nil {
		return defaultIDGenerator()
	}
	return s.idGenerator()
}

type serviceMessageInput struct {
	ClientMessageID    string                         `json:"client_message_id"`
	SourceSystem       string                         `json:"source_system"`
	SourceAccount      string                         `json:"source_account"`
	SourceMailbox      string                         `json:"source_mailbox"`
	SourceMessageID    string                         `json:"source_message_id"`
	SourceThreadID     string                         `json:"source_thread_id"`
	SourceChatID       string                         `json:"source_chat_id"`
	SourceKind         domain.CommunicationSourceKind `json:"source_kind"`
	Direction          domain.CommunicationDirection  `json:"direction"`
	SourceTimezone     string                         `json:"source_timezone"`
	SourceOccurredAt   string                         `json:"source_occurred_at"`
	SourceTimestamp    string                         `json:"source_timestamp"`
	Subject            string                         `json:"subject"`
	From               domain.MessageAddress          `json:"from"`
	To                 []domain.MessageAddress        `json:"to"`
	CC                 []domain.MessageAddress        `json:"cc"`
	BCC                []domain.MessageAddress        `json:"bcc"`
	BodyText           string                         `json:"body_text"`
	BodyHTML           string                         `json:"body_html"`
	RawHeaders         map[string]string              `json:"raw_headers"`
	ParticipantHandles []string                       `json:"participant_handles"`
}

func decodeServiceMessage(raw RawMessage) (serviceMessageInput, error) {
	var message serviceMessageInput
	if err := json.Unmarshal(raw, &message); err != nil {
		return serviceMessageInput{}, err
	}
	message.ClientMessageID = strings.TrimSpace(message.ClientMessageID)
	message.SourceSystem = strings.TrimSpace(message.SourceSystem)
	message.SourceAccount = strings.TrimSpace(message.SourceAccount)
	message.SourceMessageID = strings.TrimSpace(message.SourceMessageID)
	message.SourceTimezone = strings.TrimSpace(message.SourceTimezone)
	if message.RawHeaders == nil {
		message.RawHeaders = map[string]string{}
	}
	return message, nil
}

func extractClientMessageID(raw RawMessage) string {
	var seed struct {
		ClientMessageID string `json:"client_message_id"`
	}
	_ = json.Unmarshal(raw, &seed)
	return strings.TrimSpace(seed.ClientMessageID)
}

func (m serviceMessageInput) sourceIdentityKey() string {
	return m.SourceSystem + "\x00" + m.SourceAccount + "\x00" + m.SourceMessageID
}

func (m serviceMessageInput) validMessage(resolved ResolvedTimestamp) ValidMessage {
	return ValidMessage{
		ClientMessageID:     m.ClientMessageID,
		SourceSystem:        m.SourceSystem,
		SourceAccount:       m.SourceAccount,
		SourceMessageID:     m.SourceMessageID,
		SourceKind:          m.SourceKind,
		Direction:           m.Direction,
		OccurredAt:          resolved.OccurredAt,
		SourceThreadID:      m.SourceThreadID,
		SourceChatID:        m.SourceChatID,
		Subject:             m.Subject,
		RawHeaders:          m.RawHeaders,
		From:                m.From,
		To:                  m.To,
		CC:                  m.CC,
		BCC:                 m.BCC,
		ParticipantHandles:  m.ParticipantHandles,
		TimestampConfidence: resolved.TimestampConfidence,
	}
}

func (m serviceMessageInput) communication(owner domain.ID, conversationID domain.ID, resolved ResolvedTimestamp, id domain.ID) domain.Communication {
	return domain.Communication{
		ID:                  id,
		UserID:              owner,
		ConversationID:      conversationID,
		SourceSystem:        m.SourceSystem,
		SourceAccount:       m.SourceAccount,
		SourceMailbox:       m.SourceMailbox,
		SourceMessageID:     m.SourceMessageID,
		SourceThreadID:      m.SourceThreadID,
		SourceChatID:        m.SourceChatID,
		SourceKind:          m.SourceKind,
		Direction:           m.Direction,
		Subject:             m.Subject,
		From:                m.From,
		To:                  m.To,
		CC:                  m.CC,
		BCC:                 m.BCC,
		BodyText:            m.BodyText,
		BodyHTML:            m.BodyHTML,
		RawHeaders:          m.RawHeaders,
		ParticipantHandles:  participantHandlesForCommunication(m),
		OccurredAt:          resolved.OccurredAt,
		SourceOccurredAt:    resolved.SourceOccurredAt,
		SourceTimezone:      resolved.SourceTimezone,
		TimestampConfidence: resolved.TimestampConfidence,
		ProcessingStatus:    domain.CommunicationProcessingPending,
	}
}

func participantHandlesForCommunication(message serviceMessageInput) []string {
	if len(message.ParticipantHandles) > 0 {
		return NormalizeParticipantHandles(message.ParticipantHandles)
	}
	return conversationParticipants(message.validMessage(ResolvedTimestamp{}))
}

func serviceError(code string, message string) ValidationError {
	return ValidationError{Code: code, Message: message}
}
