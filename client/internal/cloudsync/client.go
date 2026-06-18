package cloudsync

import (
	"context"
	"time"
)

// NewClient returns a cloud sync coordinator bound to the provided external
// interfaces. The returned client is loadable during scaffolding, but behavior
// remains intentionally unimplemented until phase work begins.
func NewClient(cfg Config) *Client {
	return &Client{Config: cfg}
}

// Run uploads one source-stream run and returns the observable result. It must
// never advance durable progress unless every item in the attempted batch has a
// safe cloud outcome.
func (c *Client) Run(context.Context, RunRequest) (RunResult, error) {
	return RunResult{}, ErrNotImplemented
}

// BackoffSchedule returns the retry delays that would be used for the supplied
// total attempt budget.
func (c *Client) BackoffSchedule(int) ([]time.Duration, error) {
	return nil, ErrNotImplemented
}
