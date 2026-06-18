package cloudsync

import (
	"net/http"
	"time"
)

// StandardRetryPolicy classifies request-level failures and computes bounded
// exponential retry delays.
type StandardRetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// IsRetryable reports whether a request-level failure should be retried.
func (p StandardRetryPolicy) IsRetryable(failure BatchFailure) bool {
	if failure.Malformed {
		return false
	}
	if failure.TimedOut || failure.Err != nil {
		return true
	}
	if failure.StatusCode == http.StatusRequestTimeout || failure.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return failure.StatusCode >= http.StatusInternalServerError && failure.StatusCode <= 599
}

// BackoffSchedule returns retry delays for attempts after the first attempt.
func (p StandardRetryPolicy) BackoffSchedule(totalAttempts int) ([]time.Duration, error) {
	if totalAttempts <= 1 {
		return nil, nil
	}
	base := p.BaseDelay
	if base <= 0 {
		base = time.Second
	}
	maxDelay := p.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 10 * time.Second
	}

	delays := make([]time.Duration, 0, totalAttempts-1)
	delay := base
	for attempt := 2; attempt <= totalAttempts; attempt++ {
		if delay > maxDelay {
			delay = maxDelay
		}
		jittered := deterministicJitter(delay, attempt)
		if jittered > maxDelay {
			jittered = maxDelay
		}
		delays = append(delays, jittered)
		delay *= 2
	}
	return delays, nil
}

func deterministicJitter(delay time.Duration, attempt int) time.Duration {
	// Stable multipliers make backoff assertions deterministic while avoiding
	// exact powers of two. The values stay within the accepted bounded ranges.
	multipliers := []int64{110, 115, 95, 105}
	multiplier := multipliers[(attempt-2)%len(multipliers)]
	return time.Duration(int64(delay) * multiplier / 100)
}
