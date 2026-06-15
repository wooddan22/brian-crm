package ingestion

import (
	"testing"
	"time"

	"salesdeal/server/internal/domain"
)

func TestResolveTimestampExactRFC3339StoresCanonicalUTC(t *testing.T) {
	resolved, warnings, err := ResolveTimestamp(TimestampInput{
		SourceTimestamp: "2026-01-02T03:04:05-07:00",
		SourceTimezone:  "America/Denver",
		Clock:           fixedClock{now: time.Date(2026, time.January, 3, 0, 0, 0, 0, time.UTC)},
	})
	if err != nil {
		t.Fatalf("ResolveTimestamp() error = %v", err)
	}

	want := time.Date(2026, time.January, 2, 10, 4, 5, 0, time.UTC)
	if !resolved.OccurredAt.Equal(want) {
		t.Fatalf("OccurredAt = %s, want %s", resolved.OccurredAt, want)
	}
	if resolved.SourceOccurredAt != "2026-01-02T03:04:05-07:00" {
		t.Fatalf("SourceOccurredAt = %q, want original timestamp", resolved.SourceOccurredAt)
	}
	if resolved.SourceTimezone != "America/Denver" {
		t.Fatalf("SourceTimezone = %q, want America/Denver", resolved.SourceTimezone)
	}
	if resolved.TimestampConfidence != domain.TimestampConfidenceExact {
		t.Fatalf("TimestampConfidence = %q, want %q", resolved.TimestampConfidence, domain.TimestampConfidenceExact)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
}

func TestResolveTimestampAmbiguousUsesTimezonePrecedence(t *testing.T) {
	tests := []struct {
		name  string
		input TimestampInput
		want  time.Time
	}{
		{
			name: "message timezone first",
			input: TimestampInput{
				SourceTimestamp:     "2026-01-02 03:04:05",
				SourceTimezone:      "America/New_York",
				BatchTimezone:       "America/Chicago",
				UserDefaultTimezone: "America/Denver",
				FallbackTimezone:    "America/Los_Angeles",
			},
			want: time.Date(2026, time.January, 2, 8, 4, 5, 0, time.UTC),
		},
		{
			name: "batch timezone second",
			input: TimestampInput{
				SourceTimestamp:     "2026-01-02 03:04:05",
				BatchTimezone:       "America/Chicago",
				UserDefaultTimezone: "America/Denver",
				FallbackTimezone:    "America/Los_Angeles",
			},
			want: time.Date(2026, time.January, 2, 9, 4, 5, 0, time.UTC),
		},
		{
			name: "user default timezone third",
			input: TimestampInput{
				SourceTimestamp:     "2026-01-02 03:04:05",
				UserDefaultTimezone: "America/Denver",
				FallbackTimezone:    "America/Los_Angeles",
			},
			want: time.Date(2026, time.January, 2, 10, 4, 5, 0, time.UTC),
		},
		{
			name: "server fallback timezone last",
			input: TimestampInput{
				SourceTimestamp:  "2026-01-02 03:04:05",
				FallbackTimezone: "America/Los_Angeles",
			},
			want: time.Date(2026, time.January, 2, 11, 4, 5, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolved, warnings, err := ResolveTimestamp(tt.input)
			if err != nil {
				t.Fatalf("ResolveTimestamp() error = %v", err)
			}
			if !resolved.OccurredAt.Equal(tt.want) {
				t.Fatalf("OccurredAt = %s, want %s", resolved.OccurredAt, tt.want)
			}
			if resolved.TimestampConfidence != domain.TimestampConfidenceTimezoneInferred {
				t.Fatalf("TimestampConfidence = %q, want %q", resolved.TimestampConfidence, domain.TimestampConfidenceTimezoneInferred)
			}
			assertTimestampWarning(t, warnings, "timestamp_timezone_inferred")
		})
	}
}

func TestResolveTimestampMissingSourceUsesClockFallback(t *testing.T) {
	now := time.Date(2026, time.February, 3, 4, 5, 6, 0, time.FixedZone("MST", -7*60*60))

	resolved, warnings, err := ResolveTimestamp(TimestampInput{Clock: fixedClock{now: now}})
	if err != nil {
		t.Fatalf("ResolveTimestamp() error = %v", err)
	}

	want := now.UTC()
	if !resolved.OccurredAt.Equal(want) {
		t.Fatalf("OccurredAt = %s, want %s", resolved.OccurredAt, want)
	}
	if resolved.TimestampConfidence != domain.TimestampConfidenceServerFallback {
		t.Fatalf("TimestampConfidence = %q, want %q", resolved.TimestampConfidence, domain.TimestampConfidenceServerFallback)
	}
	assertTimestampWarning(t, warnings, "timestamp_server_fallback")
}

func TestResolveTimestampInvalidTimezoneFallsThroughOrUsesClock(t *testing.T) {
	resolved, warnings, err := ResolveTimestamp(TimestampInput{
		SourceTimestamp: "2026-01-02 03:04:05",
		SourceTimezone:  "Mars/Olympus",
		BatchTimezone:   "America/Chicago",
	})
	if err != nil {
		t.Fatalf("ResolveTimestamp() error = %v", err)
	}
	want := time.Date(2026, time.January, 2, 9, 4, 5, 0, time.UTC)
	if !resolved.OccurredAt.Equal(want) {
		t.Fatalf("OccurredAt = %s, want %s", resolved.OccurredAt, want)
	}
	if resolved.SourceTimezone != "America/Chicago" {
		t.Fatalf("SourceTimezone = %q, want fallback timezone used", resolved.SourceTimezone)
	}
	assertTimestampWarning(t, warnings, "timestamp_timezone_inferred")

	now := time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC)
	resolved, warnings, err = ResolveTimestamp(TimestampInput{
		SourceTimestamp: "2026-01-02 03:04:05",
		SourceTimezone:  "Mars/Olympus",
		Clock:           fixedClock{now: now},
	})
	if err != nil {
		t.Fatalf("ResolveTimestamp() error with unusable timezone = %v", err)
	}
	if !resolved.OccurredAt.Equal(now) {
		t.Fatalf("OccurredAt = %s, want clock fallback %s", resolved.OccurredAt, now)
	}
	if resolved.TimestampConfidence != domain.TimestampConfidenceServerFallback {
		t.Fatalf("TimestampConfidence = %q, want %q", resolved.TimestampConfidence, domain.TimestampConfidenceServerFallback)
	}
	assertTimestampWarning(t, warnings, "timestamp_server_fallback")
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

func assertTimestampWarning(t *testing.T, warnings []Warning, code string) {
	t.Helper()
	if len(warnings) == 0 {
		t.Fatalf("warnings = nil, want code %q", code)
	}
	for _, warning := range warnings {
		if warning.Code == code {
			if warning.Message == "" {
				t.Fatalf("warning %q should include a stable message", code)
			}
			return
		}
	}
	t.Fatalf("warnings = %#v, want code %q", warnings, code)
}
