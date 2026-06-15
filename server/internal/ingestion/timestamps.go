package ingestion

import (
	"strings"
	"time"

	"salesdeal/server/internal/domain"
)

type TimestampInput struct {
	SourceTimestamp     string
	SourceOccurredAt    string
	SourceTimezone      string
	BatchTimezone       string
	UserDefaultTimezone string
	FallbackTimezone    string
	Clock               Clock
}

type ResolvedTimestamp struct {
	OccurredAt          time.Time
	SourceOccurredAt    string
	SourceTimezone      string
	TimestampConfidence domain.TimestampConfidence
}

type Clock interface {
	Now() time.Time
}

func ResolveTimestamp(input TimestampInput) (ResolvedTimestamp, []Warning, error) {
	sourceTimestamp := timestampValue(input)
	if sourceTimestamp == "" {
		return clockFallback(input), []Warning{warning("timestamp_server_fallback", "source timestamp is missing; server time was used")}, nil
	}

	if exact, err := time.Parse(time.RFC3339Nano, sourceTimestamp); err == nil {
		return ResolvedTimestamp{
			OccurredAt:          exact.UTC(),
			SourceOccurredAt:    sourceTimestamp,
			SourceTimezone:      strings.TrimSpace(input.SourceTimezone),
			TimestampConfidence: domain.TimestampConfidenceExact,
		}, nil, nil
	}

	ambiguous, ok := parseAmbiguousTimestamp(sourceTimestamp)
	if !ok {
		return clockFallback(input), []Warning{warning("timestamp_server_fallback", "source timestamp could not be parsed; server time was used")}, nil
	}

	var warnings []Warning
	for _, candidate := range timezoneCandidates(input) {
		if candidate.value == "" {
			continue
		}
		location, err := time.LoadLocation(candidate.value)
		if err != nil {
			warnings = append(warnings, warning("timestamp_timezone_invalid", candidate.name+" timezone is invalid and was skipped"))
			continue
		}
		occurredAt := time.Date(
			ambiguous.Year(),
			ambiguous.Month(),
			ambiguous.Day(),
			ambiguous.Hour(),
			ambiguous.Minute(),
			ambiguous.Second(),
			ambiguous.Nanosecond(),
			location,
		)
		warnings = append(warnings, warning("timestamp_timezone_inferred", "source timestamp timezone was inferred"))
		return ResolvedTimestamp{
			OccurredAt:          occurredAt.UTC(),
			SourceOccurredAt:    sourceTimestamp,
			SourceTimezone:      candidate.value,
			TimestampConfidence: domain.TimestampConfidenceTimezoneInferred,
		}, warnings, nil
	}

	warnings = append(warnings, warning("timestamp_server_fallback", "source timestamp timezone could not be resolved; server time was used"))
	return clockFallback(input), warnings, nil
}

type timezoneCandidate struct {
	name  string
	value string
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

func parseAmbiguousTimestamp(value string) (time.Time, bool) {
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
	} {
		parsed, err := time.ParseInLocation(layout, value, time.UTC)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func timezoneCandidates(input TimestampInput) []timezoneCandidate {
	return []timezoneCandidate{
		{name: "source", value: strings.TrimSpace(input.SourceTimezone)},
		{name: "batch", value: strings.TrimSpace(input.BatchTimezone)},
		{name: "user default", value: strings.TrimSpace(input.UserDefaultTimezone)},
		{name: "server fallback", value: strings.TrimSpace(input.FallbackTimezone)},
	}
}

func clockFallback(input TimestampInput) ResolvedTimestamp {
	clock := input.Clock
	if clock == nil {
		clock = systemClock{}
	}
	return ResolvedTimestamp{
		OccurredAt:          clock.Now().UTC(),
		SourceOccurredAt:    timestampValue(input),
		SourceTimezone:      "",
		TimestampConfidence: domain.TimestampConfidenceServerFallback,
	}
}

func timestampValue(input TimestampInput) string {
	if value := strings.TrimSpace(input.SourceTimestamp); value != "" {
		return value
	}
	return strings.TrimSpace(input.SourceOccurredAt)
}

func warning(code string, message string) Warning {
	return Warning{Code: code, Message: message}
}
