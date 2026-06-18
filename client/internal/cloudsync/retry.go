package cloudsync

import "time"

// StandardRetryPolicy classifies request-level failures and computes bounded
// exponential retry delays.
type StandardRetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// IsRetryable reports whether a request-level failure should be retried.
func (p StandardRetryPolicy) IsRetryable(BatchFailure) bool {
	panic(ErrNotImplemented)
}

// BackoffSchedule returns retry delays for attempts after the first attempt.
func (p StandardRetryPolicy) BackoffSchedule(int) ([]time.Duration, error) {
	return nil, ErrNotImplemented
}
