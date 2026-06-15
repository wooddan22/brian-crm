package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"salesdeal/server/internal/domain"
)

var ErrCommunicationRepositoryNotImplemented = errors.New("communication repository not implemented")

type CommunicationRepository struct {
	db *pgxpool.Pool
}

type DuplicateCommunication struct {
	CommunicationID domain.ID
	ConversationID  domain.ID
}

type CreateCommunicationInput struct {
	Communication   domain.Communication
	Conversation    domain.Conversation
	FailAfterInsert bool
}

func NewCommunicationRepository(db *pgxpool.Pool) *CommunicationRepository {
	return &CommunicationRepository{db: db}
}

func (r *CommunicationRepository) FindDuplicate(ctx context.Context, owner domain.ID, sourceSystem string, sourceAccount string, sourceMessageID string) (DuplicateCommunication, error) {
	var duplicate DuplicateCommunication
	err := r.db.QueryRow(ctx, `
		SELECT id::text, conversation_id::text
		FROM communications
		WHERE user_id = $1::uuid
		  AND source_system = $2
		  AND source_account = $3
		  AND source_message_id = $4
	`, owner, sourceSystem, sourceAccount, sourceMessageID).Scan(&duplicate.CommunicationID, &duplicate.ConversationID)
	if err != nil {
		return DuplicateCommunication{}, mapPostgresError(err)
	}
	return duplicate, nil
}

func (r *CommunicationRepository) CreateWithConversation(ctx context.Context, owner domain.ID, input CreateCommunicationInput) (domain.Communication, domain.Conversation, error) {
	if r == nil || r.db == nil {
		return domain.Communication{}, domain.Conversation{}, ErrCommunicationRepositoryNotImplemented
	}
	communication := prepareCommunicationForWrite(owner, input.Communication)
	conversation := prepareConversationForWrite(owner, input.Conversation, communication)
	communication.ConversationID = conversation.ID

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Communication{}, domain.Conversation{}, err
	}
	defer rollback(ctx, tx)

	if err := ensureConversation(ctx, tx, conversation); err != nil {
		return domain.Communication{}, domain.Conversation{}, err
	}

	createdCommunication, err := insertCommunication(ctx, tx, communication)
	if err != nil {
		return domain.Communication{}, domain.Conversation{}, mapPostgresError(err)
	}
	if input.FailAfterInsert {
		return domain.Communication{}, domain.Conversation{}, errors.New("injected failure after communication insert")
	}

	updatedConversation, err := incrementConversationAggregate(ctx, tx, conversation, createdCommunication)
	if err != nil {
		return domain.Communication{}, domain.Conversation{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Communication{}, domain.Conversation{}, err
	}
	createdCommunication.ConversationID = updatedConversation.ID
	return createdCommunication, updatedConversation, nil
}

func prepareCommunicationForWrite(owner domain.ID, communication domain.Communication) domain.Communication {
	now := time.Now().UTC()
	communication.UserID = owner
	communication.OrganizationID = nil
	if communication.ID == "" {
		communication.ID = domain.ID(newUUID())
	}
	if communication.ProcessingStatus == "" {
		communication.ProcessingStatus = domain.CommunicationProcessingPending
	}
	if communication.SourceKind == "" {
		communication.SourceKind = domain.CommunicationSourceKindEmail
	}
	if communication.Direction == "" {
		communication.Direction = domain.CommunicationDirectionInbound
	}
	if communication.OccurredAt.IsZero() {
		communication.OccurredAt = now
	}
	communication.OccurredAt = communication.OccurredAt.UTC()
	if communication.TimestampConfidence == "" {
		communication.TimestampConfidence = domain.TimestampConfidenceServerFallback
	}
	if communication.CreatedAt.IsZero() {
		communication.CreatedAt = now
	}
	if communication.UpdatedAt.IsZero() {
		communication.UpdatedAt = communication.CreatedAt
	}
	return communication
}

func prepareConversationForWrite(owner domain.ID, conversation domain.Conversation, communication domain.Communication) domain.Conversation {
	now := time.Now().UTC()
	conversation.UserID = owner
	conversation.OrganizationID = nil
	if conversation.ID == "" {
		if communication.ConversationID != "" {
			conversation.ID = communication.ConversationID
		} else {
			conversation.ID = domain.ID(newUUID())
		}
	}
	if conversation.SourceSystem == "" {
		conversation.SourceSystem = communication.SourceSystem
	}
	if conversation.SourceAccount == "" {
		conversation.SourceAccount = communication.SourceAccount
	}
	if conversation.SourceKind == "" {
		conversation.SourceKind = communication.SourceKind
	}
	if conversation.SourceThreadID == "" {
		conversation.SourceThreadID = communication.SourceThreadID
	}
	if conversation.SourceChatID == "" {
		conversation.SourceChatID = communication.SourceChatID
	}
	if conversation.FirstMessageAt.IsZero() {
		conversation.FirstMessageAt = communication.OccurredAt
	}
	if conversation.LastMessageAt.IsZero() {
		conversation.LastMessageAt = communication.OccurredAt
	}
	if len(conversation.ParticipantHandles) == 0 {
		conversation.ParticipantHandles = communication.ParticipantHandles
	}
	if conversation.CreatedAt.IsZero() {
		conversation.CreatedAt = now
	}
	if conversation.UpdatedAt.IsZero() {
		conversation.UpdatedAt = conversation.CreatedAt
	}
	return conversation
}

func ensureConversation(ctx context.Context, tx pgx.Tx, conversation domain.Conversation) error {
	participantSummary, err := json.Marshal(normalizedStrings(conversation.ParticipantHandles))
	if err != nil {
		return err
	}
	headerIDs, err := json.Marshal(normalizedStrings(conversation.HeaderMessageIDs))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO conversations (
			id, user_id, organization_id, source_system, source_account, source_kind,
			source_thread_id, source_chat_id, normalized_subject, participant_summary_json,
			header_message_ids_json, first_message_at, last_message_at, message_count,
			created_at, updated_at
		)
		VALUES (
			$1::uuid, $2::uuid, NULL, $3, $4, $5, $6, $7, $8, $9::jsonb,
			$10::jsonb, $11, $12, 0, $13, $14
		)
		ON CONFLICT (id) DO NOTHING
	`, conversation.ID, conversation.UserID, conversation.SourceSystem, conversation.SourceAccount, conversation.SourceKind,
		conversation.SourceThreadID, conversation.SourceChatID, conversation.NormalizedSubject, string(participantSummary),
		string(headerIDs), nullableTime(conversation.FirstMessageAt), nullableTime(conversation.LastMessageAt),
		conversation.CreatedAt, conversation.UpdatedAt)
	if err != nil {
		return mapPostgresError(err)
	}
	return nil
}

func insertCommunication(ctx context.Context, tx pgx.Tx, communication domain.Communication) (domain.Communication, error) {
	fromJSON, err := json.Marshal(communication.From)
	if err != nil {
		return domain.Communication{}, err
	}
	toJSON, err := json.Marshal(communication.To)
	if err != nil {
		return domain.Communication{}, err
	}
	ccJSON, err := json.Marshal(communication.CC)
	if err != nil {
		return domain.Communication{}, err
	}
	bccJSON, err := json.Marshal(communication.BCC)
	if err != nil {
		return domain.Communication{}, err
	}
	rawHeadersJSON, err := json.Marshal(communication.RawHeaders)
	if err != nil {
		return domain.Communication{}, err
	}
	participantHandlesJSON, err := json.Marshal(normalizedStrings(communication.ParticipantHandles))
	if err != nil {
		return domain.Communication{}, err
	}

	return scanCommunication(tx.QueryRow(ctx, `
		INSERT INTO communications (
			id, user_id, organization_id, deal_id, conversation_id,
			source_system, source_account, source_mailbox, source_message_id,
			source_thread_id, source_chat_id, source_kind, direction, subject,
			from_json, to_json, cc_json, bcc_json, body_text, body_html,
			raw_headers_json, participant_handles_json, occurred_at,
			source_occurred_at, source_timezone, timestamp_confidence,
			sent_at, received_at, processing_status, created_at, updated_at
		)
		VALUES (
			$1::uuid, $2::uuid, NULL, $3::uuid, $4::uuid,
			$5, $6, $7, $8, $9, $10, $11, $12, $13,
			$14::jsonb, $15::jsonb, $16::jsonb, $17::jsonb, $18, $19,
			$20::jsonb, $21::jsonb, $22, $23, $24, $25,
			$26, $27, $28, $29, $30
		)
		RETURNING
			id::text, user_id::text, organization_id::text, deal_id::text, conversation_id::text,
			source_system, source_account, source_mailbox, source_message_id,
			source_thread_id, source_chat_id, source_kind, direction, subject,
			from_json, to_json, cc_json, bcc_json, body_text, body_html,
			raw_headers_json, participant_handles_json, occurred_at,
			source_occurred_at, source_timezone, timestamp_confidence,
			sent_at, received_at, processing_status, created_at, updated_at
	`, communication.ID, communication.UserID, communication.DealID, communication.ConversationID,
		communication.SourceSystem, communication.SourceAccount, communication.SourceMailbox, communication.SourceMessageID,
		communication.SourceThreadID, communication.SourceChatID, communication.SourceKind, communication.Direction,
		communication.Subject, string(fromJSON), string(toJSON), string(ccJSON), string(bccJSON),
		communication.BodyText, communication.BodyHTML, string(rawHeadersJSON), string(participantHandlesJSON),
		communication.OccurredAt, communication.SourceOccurredAt, communication.SourceTimezone, communication.TimestampConfidence,
		communication.SentAt, communication.ReceivedAt, communication.ProcessingStatus,
		communication.CreatedAt, communication.UpdatedAt))
}

func incrementConversationAggregate(ctx context.Context, tx pgx.Tx, conversation domain.Conversation, communication domain.Communication) (domain.Conversation, error) {
	participantSummary, err := json.Marshal(normalizedStrings(conversation.ParticipantHandles))
	if err != nil {
		return domain.Conversation{}, err
	}
	headerIDs, err := json.Marshal(normalizedStrings(conversation.HeaderMessageIDs))
	if err != nil {
		return domain.Conversation{}, err
	}
	updatedAt := time.Now().UTC()
	if conversation.UpdatedAt.After(updatedAt) {
		updatedAt = conversation.UpdatedAt
	}
	updated, err := scanConversation(tx.QueryRow(ctx, `
		UPDATE conversations
		SET participant_summary_json = CASE
		        WHEN $3::jsonb = '[]'::jsonb THEN participant_summary_json
		        ELSE $3::jsonb
		    END,
		    header_message_ids_json = CASE
		        WHEN $4::jsonb = '[]'::jsonb THEN header_message_ids_json
		        ELSE $4::jsonb
		    END,
		    first_message_at = CASE
		        WHEN first_message_at IS NULL THEN $5
		        WHEN $5 < first_message_at THEN $5
		        ELSE first_message_at
		    END,
		    last_message_at = CASE
		        WHEN last_message_at IS NULL THEN $6
		        WHEN $6 > last_message_at THEN $6
		        ELSE last_message_at
		    END,
		    message_count = message_count + 1,
		    updated_at = $7
		WHERE id = $1::uuid AND user_id = $2::uuid
		RETURNING
			id::text, user_id::text, organization_id::text, source_system, source_account,
			source_kind, source_thread_id, source_chat_id, normalized_subject,
			participant_summary_json, header_message_ids_json, first_message_at,
			last_message_at, message_count, created_at, updated_at
	`, conversation.ID, conversation.UserID, string(participantSummary), string(headerIDs), communication.OccurredAt, communication.OccurredAt, updatedAt))
	if err != nil {
		return domain.Conversation{}, mapPostgresError(err)
	}
	return updated, nil
}

func scanCommunication(row rowScanner) (domain.Communication, error) {
	var communication domain.Communication
	var organizationID pgtype.Text
	var dealID pgtype.Text
	var fromJSON []byte
	var toJSON []byte
	var ccJSON []byte
	var bccJSON []byte
	var rawHeadersJSON []byte
	var participantHandlesJSON []byte
	var sentAt pgtype.Timestamptz
	var receivedAt pgtype.Timestamptz
	if err := row.Scan(
		&communication.ID,
		&communication.UserID,
		&organizationID,
		&dealID,
		&communication.ConversationID,
		&communication.SourceSystem,
		&communication.SourceAccount,
		&communication.SourceMailbox,
		&communication.SourceMessageID,
		&communication.SourceThreadID,
		&communication.SourceChatID,
		&communication.SourceKind,
		&communication.Direction,
		&communication.Subject,
		&fromJSON,
		&toJSON,
		&ccJSON,
		&bccJSON,
		&communication.BodyText,
		&communication.BodyHTML,
		&rawHeadersJSON,
		&participantHandlesJSON,
		&communication.OccurredAt,
		&communication.SourceOccurredAt,
		&communication.SourceTimezone,
		&communication.TimestampConfidence,
		&sentAt,
		&receivedAt,
		&communication.ProcessingStatus,
		&communication.CreatedAt,
		&communication.UpdatedAt,
	); err != nil {
		return domain.Communication{}, mapPostgresError(err)
	}
	if organizationID.Valid {
		id := domain.ID(organizationID.String)
		communication.OrganizationID = &id
	}
	if dealID.Valid {
		id := domain.ID(dealID.String)
		communication.DealID = &id
	}
	if sentAt.Valid {
		value := sentAt.Time
		communication.SentAt = &value
	}
	if receivedAt.Valid {
		value := receivedAt.Time
		communication.ReceivedAt = &value
	}
	if err := decodeJSON(fromJSON, &communication.From); err != nil {
		return domain.Communication{}, err
	}
	if err := decodeJSON(toJSON, &communication.To); err != nil {
		return domain.Communication{}, err
	}
	if err := decodeJSON(ccJSON, &communication.CC); err != nil {
		return domain.Communication{}, err
	}
	if err := decodeJSON(bccJSON, &communication.BCC); err != nil {
		return domain.Communication{}, err
	}
	if err := decodeJSON(rawHeadersJSON, &communication.RawHeaders); err != nil {
		return domain.Communication{}, err
	}
	if err := decodeJSON(participantHandlesJSON, &communication.ParticipantHandles); err != nil {
		return domain.Communication{}, err
	}
	return communication, nil
}

func scanConversation(row rowScanner) (domain.Conversation, error) {
	var conversation domain.Conversation
	var organizationID pgtype.Text
	var participantSummaryJSON []byte
	var headerIDsJSON []byte
	var firstMessageAt pgtype.Timestamptz
	var lastMessageAt pgtype.Timestamptz
	if err := row.Scan(
		&conversation.ID,
		&conversation.UserID,
		&organizationID,
		&conversation.SourceSystem,
		&conversation.SourceAccount,
		&conversation.SourceKind,
		&conversation.SourceThreadID,
		&conversation.SourceChatID,
		&conversation.NormalizedSubject,
		&participantSummaryJSON,
		&headerIDsJSON,
		&firstMessageAt,
		&lastMessageAt,
		&conversation.MessageCount,
		&conversation.CreatedAt,
		&conversation.UpdatedAt,
	); err != nil {
		return domain.Conversation{}, mapPostgresError(err)
	}
	if organizationID.Valid {
		id := domain.ID(organizationID.String)
		conversation.OrganizationID = &id
	}
	if firstMessageAt.Valid {
		conversation.FirstMessageAt = firstMessageAt.Time
	}
	if lastMessageAt.Valid {
		conversation.LastMessageAt = lastMessageAt.Time
	}
	if err := decodeJSON(participantSummaryJSON, &conversation.ParticipantHandles); err != nil {
		return domain.Conversation{}, err
	}
	if err := decodeJSON(headerIDsJSON, &conversation.HeaderMessageIDs); err != nil {
		return domain.Conversation{}, err
	}
	return conversation, nil
}

func decodeJSON(data []byte, dest any) error {
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("decode postgres json: %w", err)
	}
	return nil
}

func normalizedStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	seen := map[string]struct{}{}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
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

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}
