package ingestion

import (
	"strings"
	"testing"
)

func TestValidateMessageRejectsForbiddenFieldsDeterministically(t *testing.T) {
	raw := validRawMessage(`{
		"user_id":"submitted-user",
		"organization_id":"submitted-org",
		"deal_id":"submitted-deal",
		"conversation_id":"submitted-conversation",
		"id":"submitted-id",
		"communication_id":"submitted-communication",
		"processing_status":"processed",
		"ai_triage_outcome":"matched_existing",
		"classification":"sales"
	}`)

	errors := ValidateMessage(raw)

	assertValidationFields(t, errors, []string{
		"ai_triage_outcome",
		"classification",
		"communication_id",
		"conversation_id",
		"deal_id",
		"id",
		"organization_id",
		"processing_status",
		"user_id",
	})
	for _, err := range errors {
		if err.Code != "forbidden_field" {
			t.Fatalf("error for %s code = %q, want forbidden_field", err.Field, err.Code)
		}
		if err.Message == "" {
			t.Fatalf("error for %s should include a stable message", err.Field)
		}
	}
}

func TestValidateMessageRejectsMissingRequiredIdentityFields(t *testing.T) {
	raw := RawMessage(`{"source_kind":"email","direction":"inbound"}`)

	errors := ValidateMessage(raw)

	assertValidationFields(t, errors, []string{
		"client_message_id",
		"source_account",
		"source_message_id",
		"source_system",
	})
	for _, err := range errors {
		if err.Code != "required" {
			t.Fatalf("error for %s code = %q, want required", err.Field, err.Code)
		}
	}
}

func TestValidateMessageRejectsUnsupportedSourceAndEnumValues(t *testing.T) {
	raw := RawMessage(`{
		"client_message_id":"client-1",
		"source_system":"gmail",
		"source_account":"mail@example.com",
		"source_message_id":"source-1",
		"source_kind":"calendar",
		"direction":"sideways"
	}`)

	errors := ValidateMessage(raw)

	assertValidationFields(t, errors, []string{"direction", "source_kind", "source_system"})
	assertValidationCode(t, errors, "source_system", "unsupported_source_system")
	assertValidationCode(t, errors, "source_kind", "invalid_enum")
	assertValidationCode(t, errors, "direction", "invalid_enum")
}

func TestValidateMessageAcceptsSupportedAppleMailAndIMessageSources(t *testing.T) {
	tests := []struct {
		name string
		raw  RawMessage
	}{
		{
			name: "apple mail",
			raw: RawMessage(`{
				"client_message_id":"client-1",
				"source_system":"apple_mail",
				"source_account":"mail@example.com",
				"source_message_id":"source-1",
				"source_kind":"email",
				"direction":"inbound"
			}`),
		},
		{
			name: "imessage",
			raw: RawMessage(`{
				"client_message_id":"client-2",
				"source_system":"imessage",
				"source_account":"icloud@example.com",
				"source_message_id":"source-2",
				"source_kind":"imessage",
				"direction":"outbound"
			}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if errors := ValidateMessage(tt.raw); len(errors) != 0 {
				t.Fatalf("ValidateMessage() returned errors: %#v", errors)
			}
		})
	}
}

func TestValidateMessageRejectsOversizedItemFieldsByBytes(t *testing.T) {
	tests := []struct {
		name  string
		field string
		raw   RawMessage
	}{
		{
			name:  "body text",
			field: "body_text",
			raw:   validRawMessage(`{"body_text":"` + strings.Repeat("x", MaxBodyTextBytes+1) + `"}`),
		},
		{
			name:  "body html",
			field: "body_html",
			raw:   validRawMessage(`{"body_html":"` + strings.Repeat("x", MaxBodyHTMLBytes+1) + `"}`),
		},
		{
			name:  "raw headers",
			field: "raw_headers",
			raw:   validRawMessage(`{"raw_headers":{"x-large":"` + strings.Repeat("x", MaxRawHeadersBytes+1) + `"}}`),
		},
		{
			name:  "body text multibyte",
			field: "body_text",
			raw:   validRawMessage(`{"body_text":"` + strings.Repeat("é", MaxBodyTextBytes/2+1) + `"}`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errors := ValidateMessage(tt.raw)
			assertValidationFields(t, errors, []string{tt.field})
			assertValidationCode(t, errors, tt.field, "too_large")
		})
	}
}

func validRawMessage(extraObjectFields string) RawMessage {
	base := `{
		"client_message_id":"client-1",
		"source_system":"apple_mail",
		"source_account":"mail@example.com",
		"source_message_id":"source-1",
		"source_kind":"email",
		"direction":"inbound"`
	extra := strings.TrimSpace(extraObjectFields)
	if extra != "" && extra != "{}" {
		extra = strings.TrimPrefix(extra, "{")
		extra = strings.TrimSuffix(extra, "}")
		base += "," + extra
	}
	return RawMessage(base + "}")
}

func assertValidationFields(t *testing.T, errors []ValidationError, want []string) {
	t.Helper()
	if len(errors) != len(want) {
		t.Fatalf("got %d validation errors %#v, want fields %v", len(errors), errors, want)
	}
	for i, field := range want {
		if errors[i].Field != field {
			t.Fatalf("error %d field = %q, want %q; all errors=%#v", i, errors[i].Field, field, errors)
		}
	}
}

func assertValidationCode(t *testing.T, errors []ValidationError, field string, want string) {
	t.Helper()
	for _, err := range errors {
		if err.Field == field {
			if err.Code != want {
				t.Fatalf("error for %s code = %q, want %q", field, err.Code, want)
			}
			if err.Message == "" {
				t.Fatalf("error for %s should include a stable message", field)
			}
			return
		}
	}
	t.Fatalf("missing validation error for %s in %#v", field, errors)
}
