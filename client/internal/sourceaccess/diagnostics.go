package sourceaccess

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

const redactionMarker = "[REDACTED]"

var (
	bearerTokenPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	pairingCodePattern = regexp.MustCompile(`\bPAIR-[A-Za-z0-9-]+\b`)
	localPathPattern   = regexp.MustCompile(`/Users/[^\r\n]+`)
	rawHeaderPattern   = regexp.MustCompile(`(?im)^(Authorization|Cookie|Message-ID|In-Reply-To|References|From|To|Subject|Date):[^\r\n]*`)
	rawSQLPattern      = regexp.MustCompile(`(?im)\b(SELECT|INSERT|UPDATE|DELETE)\b[^\r\n]*\b(FROM|INTO|SET)\b[^\r\n]*`)
)

// DiagnosticIdentity contains non-private app and platform fields included in
// source-access support diagnostics.
type DiagnosticIdentity struct {
	MacOSVersion string
	AppName      string
	BundleID     string
}

// BuildDiagnostics renders a sanitized support diagnostics string from the
// persisted source-access snapshot.
func BuildDiagnostics(snapshot Snapshot, identity DiagnosticIdentity) string {
	var b strings.Builder
	fmt.Fprintf(&b, "source access diagnostics\n")
	fmt.Fprintf(&b, "macOS: %s\n", defaultDiagnosticValue(identity.MacOSVersion))
	fmt.Fprintf(&b, "app: %s\n", defaultDiagnosticValue(identity.AppName))
	fmt.Fprintf(&b, "bundle: %s\n", defaultDiagnosticValue(identity.BundleID))

	for _, source := range sortedSources(snapshot.LatestStates) {
		state := snapshot.LatestStates[source]
		summary := latestSummaryFor(snapshot.Summaries, source)
		fmt.Fprintf(&b, "\nsource: %s\n", source)
		fmt.Fprintf(&b, "state: %s\n", state)
		fmt.Fprintf(&b, "last checked: %s\n", formatDiagnosticTime(summary.CheckedAt))
		fmt.Fprintf(&b, "last successful access check: %s\n", formatDiagnosticTime(snapshot.LastSuccessfulCheck[source]))
		fmt.Fprintf(&b, "failure category: %s\n", defaultDiagnosticValue(summary.FailureCategory))
		fmt.Fprintf(&b, "expected path category: %s\n", defaultDiagnosticValue(summary.ExpectedPathCategory))
	}

	return RedactDiagnosticsText(b.String(), nil)
}

// RedactDiagnosticsText removes private message data, local paths, raw headers,
// pairing codes, bearer tokens, raw SQL snippets, and caller-provided sensitive
// values from diagnostics surfaces.
func RedactDiagnosticsText(text string, sensitiveValues []string) string {
	redacted := text
	for _, value := range sensitiveValues {
		if value == "" {
			continue
		}
		redacted = strings.ReplaceAll(redacted, value, redactionMarker)
	}
	redacted = bearerTokenPattern.ReplaceAllString(redacted, redactionMarker)
	redacted = pairingCodePattern.ReplaceAllString(redacted, redactionMarker)
	redacted = rawHeaderPattern.ReplaceAllString(redacted, "$1: "+redactionMarker)
	redacted = rawSQLPattern.ReplaceAllString(redacted, redactionMarker)
	redacted = localPathPattern.ReplaceAllString(redacted, redactionMarker)
	return redacted
}

func (s Service) diagnostics(ctx context.Context, identity DiagnosticIdentity) (Outcome, error) {
	if s.Store == nil {
		return Outcome{}, ErrNotImplemented
	}
	snapshot, err := s.Store.LoadAccessSnapshot(ctx)
	if err != nil {
		return recoverableDiagnosticsOutcome(), err
	}
	summaries, err := s.Store.LoadAccessSummaries(ctx, 50)
	if err != nil {
		return recoverableDiagnosticsOutcome(), err
	}
	snapshot.Summaries = summaries
	return Outcome{
		PersistedLatestStates:         cloneStates(snapshot.LatestStates),
		LastSuccessfulAccessCheckTime: cloneTimes(snapshot.LastSuccessfulCheck),
		PersistedAccessCheckSummaries: append([]Summary(nil), summaries...),
		Diagnostics:                   BuildDiagnostics(snapshot, identity),
	}, nil
}

func recoverableDiagnosticsOutcome() Outcome {
	return Outcome{RecoverableErrorShown: true, Crashed: false}
}

func sortedSources(states map[SourceName]AccessState) []SourceName {
	sources := make([]SourceName, 0, len(states))
	for source := range states {
		sources = append(sources, source)
	}
	sort.Slice(sources, func(i, j int) bool {
		return sources[i] < sources[j]
	})
	return sources
}

func latestSummaryFor(summaries []Summary, source SourceName) Summary {
	var latest Summary
	for _, summary := range summaries {
		if summary.Source != source {
			continue
		}
		if latest.CheckedAt.IsZero() || summary.CheckedAt.After(latest.CheckedAt) {
			latest = summary
		}
	}
	return latest
}

func defaultDiagnosticValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	return value
}

func formatDiagnosticTime(value time.Time) string {
	if value.IsZero() {
		return "unknown"
	}
	return value.UTC().Format(time.RFC3339)
}

func cloneStates(states map[SourceName]AccessState) map[SourceName]AccessState {
	if states == nil {
		return nil
	}
	out := make(map[SourceName]AccessState, len(states))
	for source, state := range states {
		out[source] = state
	}
	return out
}

func cloneTimes(times map[SourceName]time.Time) map[SourceName]time.Time {
	if times == nil {
		return nil
	}
	out := make(map[SourceName]time.Time, len(times))
	for source, value := range times {
		out[source] = value
	}
	return out
}
