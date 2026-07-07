package manualsync

import (
	"context"
	"regexp"
	"strings"
	"sync"

	"salesdeal/client/internal/cloudsync"
	"salesdeal/client/internal/syncengine"
)

// MemoryStatusStore keeps the app-facing Manual Sync progress, diagnostics,
// and bounded recent run history used by the desktop status surfaces.
type MemoryStatusStore struct {
	mu         sync.Mutex
	progress   []ProgressEvent
	history    []RunSummary
	diagnostic []string
}

// RecordProgress stores one sanitized compact Manual Sync progress snapshot.
func (s *MemoryStatusStore) RecordProgress(_ context.Context, event ProgressEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = append(s.progress, sanitizeProgressEvent(event))
	return nil
}

// RecordRunSummary stores one sanitized Manual Sync run summary, keeping only
// the most recent 50 entries.
func (s *MemoryStatusStore) RecordRunSummary(_ context.Context, summary RunSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, sanitizeManualRunSummary(summary))
	if len(s.history) > 50 {
		s.history = cloneRunSummaries(s.history[len(s.history)-50:])
	}
	return nil
}

// RecordDiagnostic stores one sanitized diagnostic string for support surfaces.
func (s *MemoryStatusStore) RecordDiagnostic(_ context.Context, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	diagnostic := sanitizeManualDiagnostic(value)
	if diagnostic != "" {
		s.diagnostic = append(s.diagnostic, diagnostic)
	}
	return nil
}

// ProgressEvents returns a defensive copy of recorded progress snapshots.
func (s *MemoryStatusStore) ProgressEvents() []ProgressEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ProgressEvent(nil), s.progress...)
}

// PersistedHistory returns a defensive copy of bounded run history in
// chronological order.
func (s *MemoryStatusStore) PersistedHistory() []RunSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneRunSummaries(s.history)
}

// LatestRunSummary returns the newest persisted run summary.
func (s *MemoryStatusStore) LatestRunSummary() RunSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.history) == 0 {
		return RunSummary{}
	}
	return cloneRunSummary(s.history[len(s.history)-1])
}

// AllDiagnostics returns a defensive copy of support diagnostics.
func (s *MemoryStatusStore) AllDiagnostics() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.diagnostic...)
}

type diagnosticRecorder interface {
	RecordDiagnostic(context.Context, string) error
}

func recordManualDiagnostic(ctx context.Context, recorder StatusRecorder, value string) error {
	if recorder == nil {
		return nil
	}
	if diagnosticRecorder, ok := recorder.(diagnosticRecorder); ok {
		return diagnosticRecorder.RecordDiagnostic(ctx, value)
	}
	return nil
}

func sanitizeProgressEvent(event ProgressEvent) ProgressEvent {
	event.Status = sanitizeManualDiagnostic(event.Status)
	if strings.TrimSpace(event.Status) == "" || event.Status == "diagnostic redacted" {
		event.Status = "Syncing Apple Mail"
	}
	event.StreamContext = sanitizeManualContext(event.StreamContext)
	event.LatestError = sanitizeManualDiagnostic(event.LatestError)
	if event.LatestError == "diagnostic redacted" {
		event.LatestError = ""
	}
	return event
}

func sanitizeManualRunSummary(summary RunSummary) RunSummary {
	summary.SourceSummaries = cloneStreamSummaries(summary.SourceSummaries)
	summary.Watermark = sanitizeManualContext(summary.Watermark)
	if len(summary.SanitizedErrors) > 0 {
		errors := make([]string, 0, len(summary.SanitizedErrors))
		for _, value := range summary.SanitizedErrors {
			diagnostic := sanitizeManualDiagnostic(value)
			if diagnostic != "" {
				errors = append(errors, diagnostic)
			}
		}
		summary.SanitizedErrors = errors
	}
	return summary
}

func sanitizeManualDiagnostic(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = cloudsync.SanitizeDiagnostic(value)
	value = (syncengine.Redactor{}).SanitizeDiagnostic(value)
	for _, rule := range manualDiagnosticRedactionRules {
		value = rule.pattern.ReplaceAllString(value, rule.replacement)
	}
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "diagnostic redacted"
	}
	return value
}

func sanitizeManualContext(value string) string {
	return strings.TrimSpace(manualPathRule.ReplaceAllString(value, "[redacted-path]"))
}

type manualDiagnosticRedactionRule struct {
	pattern     *regexp.Regexp
	replacement string
}

var manualDiagnosticRedactionRules = []manualDiagnosticRedactionRule{
	{pattern: regexp.MustCompile(`(?i)\braw[-_ ]?device[-_ ]?token[A-Za-z0-9._~+/=-]*\b`), replacement: "[redacted-token]"},
	{pattern: regexp.MustCompile(`(?i)\b(pairing\s+code)\s+[A-Z0-9-]+\b`), replacement: "$1 [redacted]"},
	{pattern: regexp.MustCompile(`(?i)\b(Subject|From|To|Cc|Bcc|Message-ID)\s*:\s*[^;\r\n]+`), replacement: "[redacted-header]"},
	{pattern: regexp.MustCompile(`(?i)\b(Body|body_text|body_html|message body)\s*[:=]\s*[^;\r\n]+`), replacement: "[redacted-body]"},
	{pattern: regexp.MustCompile(`(?i)\bEnvelope Index\.sqlite\b`), replacement: "[redacted-file]"},
	{pattern: regexp.MustCompile(`/Users/[^\s,;]+`), replacement: "[redacted-path]"},
	{pattern: regexp.MustCompile(`/private/(var|tmp)/[^\s,;]+`), replacement: "[redacted-path]"},
	{pattern: regexp.MustCompile(`[A-Za-z]:\\Users\\[^\\\s,;]+`), replacement: "[redacted-path]"},
}

var manualPathRule = regexp.MustCompile(`(?:/Users/[^\s,;]+|/private/(?:var|tmp)/[^\s,;]+|[A-Za-z]:\\Users\\[^\\\s,;]+)`)

func cloneRunSummaries(summaries []RunSummary) []RunSummary {
	if len(summaries) == 0 {
		return nil
	}
	cloned := make([]RunSummary, 0, len(summaries))
	for _, summary := range summaries {
		cloned = append(cloned, cloneRunSummary(summary))
	}
	return cloned
}

func cloneRunSummary(summary RunSummary) RunSummary {
	summary.SourceSummaries = cloneStreamSummaries(summary.SourceSummaries)
	summary.SanitizedErrors = append([]string(nil), summary.SanitizedErrors...)
	return summary
}

func cloneStreamSummaries(summaries []StreamSummary) []StreamSummary {
	if len(summaries) == 0 {
		return nil
	}
	return append([]StreamSummary(nil), summaries...)
}
