package localmail

import "time"

type Address struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name,omitempty"`
}

type Message struct {
	ClientMessageID    string            `json:"client_message_id,omitempty"`
	SourceSystem       string            `json:"source_system"`
	SourceAccount      string            `json:"source_account"`
	SourceMailbox      string            `json:"source_mailbox"`
	SourceMessageID    string            `json:"source_message_id"`
	SourceThreadID     string            `json:"source_thread_id,omitempty"`
	SourceChatID       string            `json:"source_chat_id,omitempty"`
	SourceKind         string            `json:"source_kind"`
	Direction          string            `json:"direction"`
	SourceTimezone     string            `json:"source_timezone,omitempty"`
	Subject            string            `json:"subject"`
	From               Address           `json:"from"`
	To                 []Address         `json:"to"`
	CC                 []Address         `json:"cc"`
	BCC                []Address         `json:"bcc"`
	BodyText           string            `json:"body_text"`
	BodyHTML           string            `json:"body_html,omitempty"`
	RawHeaders         map[string]string `json:"raw_headers,omitempty"`
	SourceOccurredAt   string            `json:"source_occurred_at,omitempty"`
	SourceTimestamp    string            `json:"source_timestamp,omitempty"`
	SentAt             *time.Time        `json:"sent_at,omitempty"`
	ReceivedAt         *time.Time        `json:"received_at,omitempty"`
	ParticipantHandles []string          `json:"participant_handles,omitempty"`
}

type ScanCursor struct {
	Account       string
	Mailbox       string
	LastMessageID string
	LastScannedAt time.Time
}
