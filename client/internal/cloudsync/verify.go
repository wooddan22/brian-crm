package cloudsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"salesdeal/client/internal/api"
	"salesdeal/client/internal/watermark"
)

// Verifier validates successful HTTP responses and classifies item outcomes
// before any watermark or quarantine write is attempted.
type Verifier struct{}

// VerifyBatch validates one response against the submitted batch and reports
// whether the batch can safely advance after durable quarantine writes.
func (v Verifier) VerifyBatch(messages []Message, response UploadBatchResponse) (VerifiedBatch, error) {
	verified := VerifiedBatch{
		Safe:        true,
		ItemResults: make([]watermark.ItemResult, 0, len(messages)),
		Progress: Progress{
			Attempted: len(messages),
		},
	}
	if response.StatusCode != http.StatusOK {
		return protocolFailure(verified, fmt.Sprintf("protocol error: expected 200 OK, got status %d", response.StatusCode))
	}

	results, err := verifiedResponseResults(messages, response)
	if err != nil {
		return protocolFailure(verified, "protocol error: malformed success response")
	}
	if len(results) != len(messages) {
		return protocolFailure(verified, fmt.Sprintf("protocol error: result count %d does not match submitted count %d", len(results), len(messages)))
	}

	messagesByClientID := make(map[string]Message, len(messages))
	for _, message := range messages {
		if strings.TrimSpace(message.ClientMessageID) == "" {
			continue
		}
		if _, exists := messagesByClientID[message.ClientMessageID]; exists {
			return protocolFailure(verified, "protocol error: duplicate submitted correlation id")
		}
		messagesByClientID[message.ClientMessageID] = message
	}

	if allResultsAreOrdered(results) {
		for i, result := range results {
			var classifyErr error
			verified, classifyErr = classifyVerifiedResult(verified, messages[i], result)
			if classifyErr != nil {
				return verified, classifyErr
			}
		}
		return verified, nil
	}

	seen := make(map[string]struct{}, len(results))
	for _, result := range results {
		clientID := strings.TrimSpace(result.ClientMessageID)
		if clientID == "" {
			return protocolFailure(verified, "protocol error: missing result correlation id")
		}
		if _, exists := seen[clientID]; exists {
			return protocolFailure(verified, "protocol error: duplicate result correlation id")
		}
		seen[clientID] = struct{}{}

		message, ok := messagesByClientID[clientID]
		if !ok {
			return protocolFailure(verified, "protocol error: extra result correlation id")
		}
		if result.SourceMessageID != "" && message.SourceMessageID != "" && result.SourceMessageID != message.SourceMessageID {
			return protocolFailure(verified, "protocol error: result source message id mismatch")
		}

		var classifyErr error
		verified, classifyErr = classifyVerifiedResult(verified, message, result)
		if classifyErr != nil {
			return verified, classifyErr
		}
	}
	for _, message := range messages {
		if _, ok := seen[message.ClientMessageID]; !ok {
			return protocolFailure(verified, "protocol error: missing result correlation id")
		}
	}
	return verified, nil
}

// SanitizeDiagnostic removes sensitive local, message, auth, and header data
// before diagnostics reach progress, quarantine, or app-facing status surfaces.
func SanitizeDiagnostic(value string) string {
	value = strings.TrimSpace(value)
	for _, pattern := range diagnosticRedactionPatterns {
		value = pattern.re.ReplaceAllString(value, pattern.replacement)
	}
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "diagnostic redacted"
	}
	return value
}

type diagnosticRedactionPattern struct {
	re          *regexp.Regexp
	replacement string
}

var diagnosticRedactionPatterns = []diagnosticRedactionPattern{
	{re: regexp.MustCompile(`(?i)Authorization\s*:\s*[^\r\n;]+`), replacement: "[redacted-header]"},
	{re: regexp.MustCompile(`(?i)Message-ID\s*:\s*[^\r\n;]+`), replacement: "[redacted-header]"},
	{re: regexp.MustCompile(`(?i)Raw-Headers?\s*[:=]\s*[^\r\n;]+`), replacement: "[redacted-header]"},
	{re: regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]+`), replacement: "[redacted-token]"},
	{re: regexp.MustCompile(`(?i)\bPAIR-[A-Z0-9-]+\b`), replacement: "[redacted-pairing-code]"},
	{re: regexp.MustCompile(`(?i)(body_text|body_html|message body|body)\s*[:=]\s*[^;\r\n]+`), replacement: "$1=[redacted-body]"},
	{re: regexp.MustCompile(`(?i)(body_text|body_html|message body|body)\s+(contained|contains|near|with)\s+[^;\r\n]+`), replacement: "$1 [redacted-body]"},
	{re: regexp.MustCompile(`/Users/[^/\s,;:]+/[^\s,;]*`), replacement: "[redacted-path]"},
	{re: regexp.MustCompile(`/private/(var|tmp)/[^\s,;]*`), replacement: "[redacted-path]"},
	{re: regexp.MustCompile(`[A-Za-z]:\\Users\\[^\\\s,;:]+\\[^\s,;]*`), replacement: "[redacted-path]"},
}

func verifiedResponseResults(messages []Message, response UploadBatchResponse) ([]ItemResult, error) {
	if strings.TrimSpace(response.Body) == "" {
		return append([]ItemResult(nil), response.Results...), nil
	}

	var decoded verifiedResponseBody
	if err := json.Unmarshal([]byte(response.Body), &decoded); err != nil {
		return nil, err
	}
	sourceByClientID := make(map[string]string, len(messages))
	for _, message := range messages {
		sourceByClientID[message.ClientMessageID] = message.SourceMessageID
	}
	results := make([]ItemResult, 0, len(decoded.Results))
	for _, result := range decoded.Results {
		sourceMessageID := strings.TrimSpace(result.SourceMessageID)
		if sourceMessageID == "" {
			sourceMessageID = sourceByClientID[result.ClientMessageID]
		}
		results = append(results, ItemResult{
			ClientMessageID: result.ClientMessageID,
			SourceMessageID: sourceMessageID,
			Status:          result.Status,
			Diagnostics:     result.Diagnostics(),
		})
	}
	return results, nil
}

type verifiedResponseBody struct {
	Results []verifiedResponseItem `json:"results"`
}

type verifiedResponseItem struct {
	ClientMessageID string                `json:"client_message_id"`
	SourceMessageID string                `json:"source_message_id"`
	Status          api.UploadStatus      `json:"status"`
	DiagnosticText  string                `json:"diagnostics"`
	Errors          []api.ValidationError `json:"errors"`
}

func (i verifiedResponseItem) Diagnostics() string {
	if strings.TrimSpace(i.DiagnosticText) != "" {
		return i.DiagnosticText
	}
	if len(i.Errors) == 0 {
		return ""
	}
	parts := make([]string, 0, len(i.Errors))
	for _, item := range i.Errors {
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("%s %s %s", item.Field, item.Code, item.Message)))
	}
	return strings.Join(parts, "; ")
}

func allResultsAreOrdered(results []ItemResult) bool {
	for _, result := range results {
		if strings.TrimSpace(result.ClientMessageID) != "" {
			return false
		}
	}
	return true
}

func classifyVerifiedResult(verified VerifiedBatch, message Message, result ItemResult) (VerifiedBatch, error) {
	sourceMessageID := firstNonEmpty(result.SourceMessageID, message.SourceMessageID, message.LocalMessage.SourceMessageID)
	switch result.Status {
	case api.UploadStatusCreated:
		verified.Progress.Created++
		verified.ItemResults = append(verified.ItemResults, watermark.ItemResult{SourceMessageID: sourceMessageID, Result: watermark.ItemResultCreated})
	case api.UploadStatusDuplicate:
		verified.Progress.Duplicate++
		verified.ItemResults = append(verified.ItemResults, watermark.ItemResult{SourceMessageID: sourceMessageID, Result: watermark.ItemResultDuplicate})
	case api.UploadStatusInvalid:
		verified.Progress.Invalid++
		verified.Progress.Quarantined++
		verified.ItemResults = append(verified.ItemResults, watermark.ItemResult{SourceMessageID: sourceMessageID, Result: watermark.ItemResultInvalid})
		diagnostic := SanitizeDiagnostic(result.Diagnostics)
		verified.Quarantines = append(verified.Quarantines, watermark.QuarantineRecord{
			SourceMessageID:   sourceMessageID,
			SourceIdentity:    firstNonEmpty(message.ClientMessageID, sourceMessageID),
			ValidationDetails: "invalid",
			Diagnostics:       diagnostic,
		})
	case api.UploadStatusError:
		verified.Safe = false
		verified.Progress.Error++
		verified.Progress.LastError = SanitizeDiagnostic(firstNonEmpty(result.Diagnostics, "unsafe item result: error"))
		verified.ItemResults = append(verified.ItemResults, watermark.ItemResult{SourceMessageID: sourceMessageID, Result: watermark.ItemResultError})
		verified.Error = errors.New(verified.Progress.LastError)
		return verified, verified.Error
	default:
		verified.Safe = false
		verified.Progress.Error++
		verified.Progress.LastError = SanitizeDiagnostic(fmt.Sprintf("protocol error: unknown item status %q", result.Status))
		verified.ItemResults = append(verified.ItemResults, watermark.ItemResult{SourceMessageID: sourceMessageID, Result: watermark.ItemResultUnknown})
		verified.Error = errors.New(verified.Progress.LastError)
		return verified, verified.Error
	}
	return verified, nil
}

func protocolFailure(verified VerifiedBatch, message string) (VerifiedBatch, error) {
	verified.Safe = false
	verified.Progress.Error++
	verified.Progress.LastError = SanitizeDiagnostic(message)
	verified.Error = errors.New(verified.Progress.LastError)
	return verified, verified.Error
}
