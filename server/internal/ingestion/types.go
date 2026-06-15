package ingestion

import (
	"encoding/json"
	"time"

	"salesdeal/server/internal/domain"
)

type RawMessage = json.RawMessage

type BatchInput struct {
	Messages       []RawMessage `json:"messages"`
	SourceTimezone string       `json:"source_timezone,omitempty"`
}

type MessageInput struct {
	ClientMessageID  string                         `json:"client_message_id"`
	SourceSystem     string                         `json:"source_system"`
	SourceAccount    string                         `json:"source_account"`
	SourceMessageID  string                         `json:"source_message_id"`
	SourceKind       domain.CommunicationSourceKind `json:"source_kind"`
	Direction        domain.CommunicationDirection  `json:"direction"`
	SourceTimezone   string                         `json:"source_timezone,omitempty"`
	SourceOccurredAt string                         `json:"source_occurred_at,omitempty"`
	SourceTimestamp  string                         `json:"source_timestamp,omitempty"`
	BodyText         string                         `json:"body_text,omitempty"`
	BodyHTML         string                         `json:"body_html,omitempty"`
	RawHeaders       map[string]string              `json:"raw_headers,omitempty"`
}

type ValidMessage struct {
	ClientMessageID     string
	SourceSystem        string
	SourceAccount       string
	SourceMessageID     string
	SourceKind          domain.CommunicationSourceKind
	Direction           domain.CommunicationDirection
	OccurredAt          time.Time
	SourceThreadID      string
	SourceChatID        string
	Subject             string
	RawHeaders          map[string]string
	From                domain.MessageAddress
	To                  []domain.MessageAddress
	CC                  []domain.MessageAddress
	BCC                 []domain.MessageAddress
	ParticipantHandles  []string
	TimestampConfidence domain.TimestampConfidence
}

type BatchResult struct {
	Results []ItemResult `json:"results"`
}

type ItemResult struct {
	ClientMessageID string            `json:"client_message_id,omitempty"`
	Status          ItemStatus        `json:"status"`
	CommunicationID domain.ID         `json:"communication_id,omitempty"`
	ConversationID  domain.ID         `json:"conversation_id,omitempty"`
	Errors          []ValidationError `json:"errors,omitempty"`
	Warnings        []Warning         `json:"warnings,omitempty"`
}

type ItemStatus string

const (
	ItemStatusCreated   ItemStatus = "created"
	ItemStatusDuplicate ItemStatus = "duplicate"
	ItemStatusInvalid   ItemStatus = "invalid"
	ItemStatusError     ItemStatus = "error"
)

type ValidationError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
