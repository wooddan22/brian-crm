package syncengine

import (
	"context"
	"regexp"
	"strings"
	"sync"
)

// DiagnosticSanitizer removes message bodies, bearer tokens, pairing codes,
// raw headers, and private local paths before any app-visible or persisted use.
type DiagnosticSanitizer interface {
	SanitizeDiagnostic(string) string
}

// StatusStore persists latest status plus bounded run/source support history.
type StatusStore interface {
	SaveStatus(context.Context, StatusSnapshot) error
	RecordRunSummary(context.Context, RunSummary) error
	LoadDiagnostics(context.Context, int) (DiagnosticsSnapshot, error)
}

// Redactor is the scaffold diagnostic sanitizer.
type Redactor struct{}

// SanitizeDiagnostic returns a support-safe diagnostic string.
func (Redactor) SanitizeDiagnostic(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	for _, rule := range diagnosticRedactionRules {
		value = rule.pattern.ReplaceAllString(value, rule.replacement)
	}
	value = whitespacePattern.ReplaceAllString(value, " ")
	return strings.TrimSpace(value)
}

// MemoryStatusStore is a scaffold status-store slot for phase tests.
type MemoryStatusStore struct {
	mu     sync.Mutex
	status StatusSnapshot
	runs   []RunSummary
}

// SaveStatus persists the latest app-visible run status.
func (s *MemoryStatusStore) SaveStatus(_ context.Context, status StatusSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = sanitizeStatusSnapshot(status, Redactor{})
	return nil
}

// RecordRunSummary persists one terminal run summary and source summaries.
func (s *MemoryStatusStore) RecordRunSummary(_ context.Context, summary RunSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, sanitizeRunSummary(summary, Redactor{}))
	if len(s.runs) > 50 {
		s.runs = append([]RunSummary(nil), s.runs[len(s.runs)-50:]...)
	}
	return nil
}

// LoadDiagnostics loads latest status plus bounded support history.
func (s *MemoryStatusStore) LoadDiagnostics(_ context.Context, limit int) (DiagnosticsSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 || limit > 50 {
		limit = 50
	}

	count := len(s.runs)
	if count > limit {
		count = limit
	}
	runs := make([]RunSummary, 0, count)
	for i := len(s.runs) - 1; i >= 0 && len(runs) < count; i-- {
		runs = append(runs, cloneRunSummary(s.runs[i]))
	}

	var latest RunSummary
	if len(runs) > 0 {
		latest = cloneRunSummary(runs[0])
	}
	return DiagnosticsSnapshot{
		Status: sanitizeStatusSnapshot(s.status, Redactor{}),
		Latest: latest,
		Runs:   runs,
	}, nil
}

type diagnosticRedactionRule struct {
	pattern     *regexp.Regexp
	replacement string
}

var diagnosticRedactionRules = []diagnosticRedactionRule{
	{pattern: regexp.MustCompile(`(?i)\b(message\s+body|body)\s*:\s*[^;\r\n]+`), replacement: "[redacted message body]"},
	{pattern: regexp.MustCompile(`(?i)\bAuthorization\s*:\s*Bearer\s+[^;\s]+`), replacement: "[redacted authorization]"},
	{pattern: regexp.MustCompile(`(?i)\bBearer\s+[^;\s]+`), replacement: "Bearer [redacted]"},
	{pattern: regexp.MustCompile(`\bPAIR-[A-Za-z0-9-]+\b`), replacement: "PAIR-[redacted]"},
	{pattern: regexp.MustCompile(`(?i)\b(Message-ID|From|To|Cc|Bcc|Subject|Date|In-Reply-To|References)\s*:\s*[^;\r\n]+`), replacement: "[redacted header]"},
	{pattern: regexp.MustCompile(`/Users/[^;\s]+`), replacement: "[redacted path]"},
	{pattern: regexp.MustCompile(`/private/var/folders/[^;\s]+`), replacement: "[redacted path]"},
}

var whitespacePattern = regexp.MustCompile(`\s+`)

func sanitizeDiagnosticWith(sanitizer DiagnosticSanitizer, value string) string {
	if sanitizer == nil {
		sanitizer = Redactor{}
	}
	return sanitizer.SanitizeDiagnostic(value)
}

func sanitizeStatusSnapshot(status StatusSnapshot, sanitizer DiagnosticSanitizer) StatusSnapshot {
	status.LatestError = sanitizeDiagnosticWith(sanitizer, status.LatestError)
	status.Sources = sanitizeSourceSummaries(status.Sources, sanitizer)
	return status
}

func sanitizeRunSummary(summary RunSummary, sanitizer DiagnosticSanitizer) RunSummary {
	summary.Sources = sanitizeSourceSummaries(summary.Sources, sanitizer)
	return summary
}

func sanitizeSourceSummaries(summaries []SourceSummary, sanitizer DiagnosticSanitizer) []SourceSummary {
	if len(summaries) == 0 {
		return nil
	}
	sanitized := make([]SourceSummary, 0, len(summaries))
	for _, summary := range summaries {
		sanitized = append(sanitized, sanitizeSourceSummary(summary, sanitizer))
	}
	return sanitized
}

func sanitizeSourceSummary(summary SourceSummary, sanitizer DiagnosticSanitizer) SourceSummary {
	if summary.Status == SourceFailed && looksLikePermissionDiagnostic(summary.Diagnostic) {
		summary.Diagnostic = permissionDiagnostic(summary.Name)
		return summary
	}
	summary.Diagnostic = sanitizeDiagnosticWith(sanitizer, summary.Diagnostic)
	return summary
}

func permissionDiagnostic(source SourceName) string {
	switch source {
	case SourceAppleMail:
		return "Apple Mail permission failure. Grant Full Disk Access and retry."
	case SourceIMessage:
		return "iMessage permission failure. Grant Full Disk Access and retry."
	default:
		return "Local source permission failure. Grant required access and retry."
	}
}

func looksLikePermissionDiagnostic(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "permission") ||
		strings.Contains(lower, "full disk access") ||
		strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "access denied")
}

func cloneRunSummary(summary RunSummary) RunSummary {
	summary.Sources = cloneSourceSummaries(summary.Sources)
	return summary
}

func cloneSourceSummaries(summaries []SourceSummary) []SourceSummary {
	if len(summaries) == 0 {
		return nil
	}
	return append([]SourceSummary(nil), summaries...)
}
