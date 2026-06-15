package ingestion

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

const (
	MaxBatchMessages   = 100
	MaxBodyTextBytes   = 1024 * 1024
	MaxBodyHTMLBytes   = 2 * 1024 * 1024
	MaxRawHeadersBytes = 64 * 1024
)

func ValidateMessage(raw RawMessage) []ValidationError {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return []ValidationError{{
			Field:   "",
			Code:    "invalid_json",
			Message: "message must be a JSON object",
		}}
	}

	var errors []ValidationError
	for _, field := range forbiddenFieldNames(fields) {
		errors = append(errors, ValidationError{
			Field:   field,
			Code:    "forbidden_field",
			Message: field + " is controlled by the server and cannot be submitted",
		})
	}

	for _, field := range []string{"client_message_id", "source_system", "source_account", "source_message_id"} {
		if stringField(fields, field) == "" {
			errors = append(errors, ValidationError{
				Field:   field,
				Code:    "required",
				Message: field + " is required",
			})
		}
	}

	if sourceSystem := stringField(fields, "source_system"); sourceSystem != "" && sourceSystem != "apple_mail" && sourceSystem != "imessage" {
		errors = append(errors, ValidationError{
			Field:   "source_system",
			Code:    "unsupported_source_system",
			Message: "source_system must be apple_mail or imessage",
		})
	}
	if sourceKind := stringField(fields, "source_kind"); sourceKind != "" && sourceKind != "email" && sourceKind != "imessage" {
		errors = append(errors, ValidationError{
			Field:   "source_kind",
			Code:    "invalid_enum",
			Message: "source_kind must be email or imessage",
		})
	}
	if direction := stringField(fields, "direction"); direction != "" && direction != "inbound" && direction != "outbound" {
		errors = append(errors, ValidationError{
			Field:   "direction",
			Code:    "invalid_enum",
			Message: "direction must be inbound or outbound",
		})
	}

	if value := stringField(fields, "body_text"); len([]byte(value)) > MaxBodyTextBytes {
		errors = append(errors, tooLargeError("body_text", MaxBodyTextBytes))
	}
	if value := stringField(fields, "body_html"); len([]byte(value)) > MaxBodyHTMLBytes {
		errors = append(errors, tooLargeError("body_html", MaxBodyHTMLBytes))
	}
	if size := rawHeadersBytes(fields["raw_headers"]); size > MaxRawHeadersBytes {
		errors = append(errors, tooLargeError("raw_headers", MaxRawHeadersBytes))
	}

	sort.SliceStable(errors, func(i, j int) bool {
		if errors[i].Field != errors[j].Field {
			return errors[i].Field < errors[j].Field
		}
		if errors[i].Code != errors[j].Code {
			return errors[i].Code < errors[j].Code
		}
		return errors[i].Message < errors[j].Message
	})
	return errors
}

func forbiddenFieldNames(fields map[string]json.RawMessage) []string {
	forbidden := map[string]struct{}{
		"user_id":           {},
		"organization_id":   {},
		"deal_id":           {},
		"conversation_id":   {},
		"id":                {},
		"communication_id":  {},
		"processing_status": {},
	}

	var names []string
	for field := range fields {
		if _, ok := forbidden[field]; ok || strings.HasPrefix(field, "ai_") || strings.HasPrefix(field, "classification") {
			names = append(names, field)
		}
	}
	sort.Strings(names)
	return names
}

func stringField(fields map[string]json.RawMessage, field string) string {
	raw, ok := fields[field]
	if !ok {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func rawHeadersBytes(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	headers := map[string]string{}
	if err := json.Unmarshal(raw, &headers); err != nil {
		return 0
	}
	var size int
	for key, value := range headers {
		size += len([]byte(key)) + len([]byte(value))
	}
	return size
}

func tooLargeError(field string, limit int) ValidationError {
	return ValidationError{
		Field:   field,
		Code:    "too_large",
		Message: field + " exceeds maximum size of " + strconv.Itoa(limit) + " bytes",
	}
}
