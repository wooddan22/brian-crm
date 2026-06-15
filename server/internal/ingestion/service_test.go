package ingestion

import (
	"context"
	"errors"
	"testing"
	"time"

	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/users"
)

func TestBatchServiceMarksLaterInBatchDuplicate(t *testing.T) {
	service, repo := newTestBatchService()
	input := BatchInput{Messages: []RawMessage{
		rawServiceMessage("client-1", "source-1"),
		rawServiceMessage("client-2", "source-1"),
	}}

	result, err := service.IngestBatch(context.Background(), "owner-1", input)
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}

	assertItem(t, result.Results, 0, "client-1", ItemStatusCreated, "communication-1", "conversation-1")
	assertItem(t, result.Results, 1, "client-2", ItemStatusDuplicate, "communication-1", "conversation-1")
	if repo.createCalls != 1 {
		t.Fatalf("repository create calls = %d, want 1", repo.createCalls)
	}
}

func TestBatchServiceReturnsExistingDuplicateWithoutMutation(t *testing.T) {
	service, repo := newTestBatchService()
	repo.duplicates[sourceKey("apple_mail", "owner@example.com", "source-1")] = DuplicateCommunication{
		CommunicationID: "existing-communication",
		ConversationID:  "existing-conversation",
	}

	result, err := service.IngestBatch(context.Background(), "owner-1", BatchInput{
		Messages: []RawMessage{rawServiceMessage("client-1", "source-1")},
	})
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}

	assertItem(t, result.Results, 0, "client-1", ItemStatusDuplicate, "existing-communication", "existing-conversation")
	if repo.createCalls != 0 {
		t.Fatalf("repository create calls = %d, want 0", repo.createCalls)
	}
}

func TestBatchServiceReturnsOrderedPartialSuccess(t *testing.T) {
	service, repo := newTestBatchService()
	input := BatchInput{Messages: []RawMessage{
		rawServiceMessage("client-1", "source-1"),
		rawServiceMessage("client-2", "source-1"),
		[]byte(`{"client_message_id":"client-3","source_system":"apple_mail","source_message_id":"source-3","source_kind":"email","direction":"inbound"}`),
	}}

	result, err := service.IngestBatch(context.Background(), "owner-1", input)
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}

	assertItem(t, result.Results, 0, "client-1", ItemStatusCreated, "communication-1", "conversation-1")
	assertItem(t, result.Results, 1, "client-2", ItemStatusDuplicate, "communication-1", "conversation-1")
	assertItem(t, result.Results, 2, "client-3", ItemStatusInvalid, "", "")
	if len(result.Results[2].Errors) == 0 {
		t.Fatalf("invalid result errors = nil, want validation details")
	}
	if repo.createCalls != 1 {
		t.Fatalf("repository create calls = %d, want 1", repo.createCalls)
	}
}

func TestBatchServiceIsolatesItemPersistenceErrors(t *testing.T) {
	service, repo := newTestBatchService()
	repo.failSourceMessageIDs["source-fail"] = errors.New("insert failed")
	input := BatchInput{Messages: []RawMessage{
		rawServiceMessage("client-1", "source-fail"),
		rawServiceMessage("client-2", "source-ok"),
	}}

	result, err := service.IngestBatch(context.Background(), "owner-1", input)
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}

	assertItem(t, result.Results, 0, "client-1", ItemStatusError, "", "")
	assertItem(t, result.Results, 1, "client-2", ItemStatusCreated, "communication-2", "conversation-2")
	if repo.createCalls != 2 {
		t.Fatalf("repository create calls = %d, want 2", repo.createCalls)
	}
}

func TestBatchServiceCreatedResultIncludesIDsAndTimestampWarnings(t *testing.T) {
	service, repo := newTestBatchService()
	input := BatchInput{
		SourceTimezone: "America/Denver",
		Messages:       []RawMessage{rawServiceMessageWithTimestamp("client-1", "source-1", "2026-01-02 03:04:05")},
	}

	result, err := service.IngestBatch(context.Background(), "owner-1", input)
	if err != nil {
		t.Fatalf("IngestBatch() error = %v", err)
	}

	assertItem(t, result.Results, 0, "client-1", ItemStatusCreated, "communication-1", "conversation-1")
	if len(result.Results[0].Warnings) == 0 {
		t.Fatalf("created result warnings = nil, want timestamp warning")
	}
	if repo.created[0].Communication.ProcessingStatus != domain.CommunicationProcessingPending {
		t.Fatalf("processing status = %q, want pending", repo.created[0].Communication.ProcessingStatus)
	}
	if repo.created[0].Communication.TimestampConfidence != domain.TimestampConfidenceTimezoneInferred {
		t.Fatalf("timestamp confidence = %q, want timezone_inferred", repo.created[0].Communication.TimestampConfidence)
	}
}

func newTestBatchService() (*BatchService, *fakeCommunicationRepository) {
	repo := &fakeCommunicationRepository{
		duplicates:            map[string]DuplicateCommunication{},
		failSourceMessageIDs:  map[string]error{},
		createdBySourceKey:    map[string]DuplicateCommunication{},
		createdConversations:  map[domain.ID]domain.Conversation{},
		nextCommunicationID:   1,
		nextConversationIndex: 1,
	}
	service := NewService(ServiceDependencies{
		Repository:    repo,
		Conversations: &fakeConversationService{repo: repo},
		UserTimezones: fakeUserTimezoneLookup{timezone: "America/Chicago"},
		Clock:         fixedClock{now: time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC)},
		IDGenerator: func() domain.ID {
			id := domain.ID("communication-" + string(rune('0'+repo.nextCommunicationID)))
			repo.nextCommunicationID++
			return id
		},
		FallbackTimezone: "UTC",
	})
	return service, repo
}

func rawServiceMessage(clientID string, sourceMessageID string) RawMessage {
	return rawServiceMessageWithTimestamp(clientID, sourceMessageID, "2026-01-02T03:04:05-07:00")
}

func rawServiceMessageWithTimestamp(clientID string, sourceMessageID string, timestamp string) RawMessage {
	return []byte(`{
		"client_message_id":"` + clientID + `",
		"source_system":"apple_mail",
		"source_account":"owner@example.com",
		"source_message_id":"` + sourceMessageID + `",
		"source_thread_id":"thread-1",
		"source_kind":"email",
		"direction":"inbound",
		"source_occurred_at":"` + timestamp + `",
		"subject":"Quarterly Review",
		"from":{"email":"alice@example.com"},
		"to":[{"email":"bob@example.com"}],
		"body_text":"hello",
		"raw_headers":{"Message-ID":"<` + sourceMessageID + `@example.com>"}
	}`)
}

func assertItem(t *testing.T, results []ItemResult, index int, clientID string, status ItemStatus, communicationID domain.ID, conversationID domain.ID) {
	t.Helper()
	if len(results) <= index {
		t.Fatalf("results length = %d, want at least %d", len(results), index+1)
	}
	got := results[index]
	if got.ClientMessageID != clientID || got.Status != status || got.CommunicationID != communicationID || got.ConversationID != conversationID {
		t.Fatalf("result[%d] = %#v, want client=%q status=%q communication=%q conversation=%q", index, got, clientID, status, communicationID, conversationID)
	}
}

type createdRecord struct {
	Communication domain.Communication
	Conversation  domain.Conversation
}

type fakeCommunicationRepository struct {
	duplicates            map[string]DuplicateCommunication
	failSourceMessageIDs  map[string]error
	createdBySourceKey    map[string]DuplicateCommunication
	createdConversations  map[domain.ID]domain.Conversation
	created               []createdRecord
	createCalls           int
	nextCommunicationID   int
	nextConversationIndex int
}

func (r *fakeCommunicationRepository) FindDuplicate(_ context.Context, _ domain.ID, sourceSystem string, sourceAccount string, sourceMessageID string) (DuplicateCommunication, error) {
	key := sourceKey(sourceSystem, sourceAccount, sourceMessageID)
	if duplicate, ok := r.duplicates[key]; ok {
		return duplicate, nil
	}
	return DuplicateCommunication{}, users.ErrNotFound
}

func (r *fakeCommunicationRepository) CreateWithConversation(_ context.Context, _ domain.ID, communication domain.Communication, conversation domain.Conversation) (domain.Communication, domain.Conversation, error) {
	r.createCalls++
	if err := r.failSourceMessageIDs[communication.SourceMessageID]; err != nil {
		return domain.Communication{}, domain.Conversation{}, err
	}
	if communication.ID == "" {
		communication.ID = domain.ID("communication-" + string(rune('0'+r.createCalls)))
	}
	if conversation.ID == "" {
		conversation.ID = domain.ID("conversation-" + string(rune('0'+r.nextConversationIndex)))
		r.nextConversationIndex++
	}
	communication.ConversationID = conversation.ID
	r.created = append(r.created, createdRecord{Communication: communication, Conversation: conversation})
	r.createdBySourceKey[sourceKey(communication.SourceSystem, communication.SourceAccount, communication.SourceMessageID)] = DuplicateCommunication{
		CommunicationID: communication.ID,
		ConversationID:  conversation.ID,
	}
	r.createdConversations[conversation.ID] = conversation
	return communication, conversation, nil
}

type fakeConversationService struct {
	repo *fakeCommunicationRepository
}

func (s *fakeConversationService) ResolveConversation(_ context.Context, _ domain.ID, msg ValidMessage) (domain.Conversation, error) {
	id := domain.ID("conversation-" + string(rune('0'+s.repo.nextConversationIndex)))
	s.repo.nextConversationIndex++
	return domain.Conversation{
		ID:                id,
		SourceSystem:      msg.SourceSystem,
		SourceAccount:     msg.SourceAccount,
		SourceKind:        msg.SourceKind,
		SourceThreadID:    msg.SourceThreadID,
		NormalizedSubject: NormalizeEmailSubject(msg.Subject),
		FirstMessageAt:    msg.OccurredAt,
		LastMessageAt:     msg.OccurredAt,
	}, nil
}

type fakeUserTimezoneLookup struct {
	timezone string
}

func (f fakeUserTimezoneLookup) DefaultTimezone(context.Context, domain.ID) (string, error) {
	return f.timezone, nil
}

func sourceKey(sourceSystem string, sourceAccount string, sourceMessageID string) string {
	return sourceSystem + "\x00" + sourceAccount + "\x00" + sourceMessageID
}
