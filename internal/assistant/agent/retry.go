package agent

import (
	"context"
	"errors"
	"time"
)

const (
	maxModelRetries   = 10
	maxTimeoutRetries = 3
	retryBaseDelay    = 2 * time.Second
	retryMaxDelay     = 10 * time.Second
	retryAfterMax     = 15 * time.Minute
)

// RetryHint says whether a failed model request may be retried and when.
type RetryHint struct {
	Retryable bool
	Timeout   bool
	After     time.Duration
}

// RetryableError describes a failure that can be retried, optionally after a provider's delay.
type RetryableError interface {
	error
	RetryHint() RetryHint
}

// retryHintOf returns a failure's retry hint when it carries one.
func retryHintOf(err error) (RetryHint, bool) {
	retryable, ok := errors.AsType[RetryableError](err)
	if !ok {
		return RetryHint{}, false
	}
	hint := retryable.RetryHint()
	return hint, hint.Retryable
}

// retryDelay returns how long to wait before the given retry attempt.
func retryDelay(opts SendOptions, attempt int, hint RetryHint) time.Duration {
	if opts.RetryDelay != nil {
		return max(opts.RetryDelay(attempt, hint), 0)
	}
	delay := retryBaseDelay
	for range attempt - 1 {
		if delay >= retryMaxDelay {
			break
		}
		delay *= 2
	}
	delay = min(delay, retryMaxDelay)
	if hint.After > delay {
		delay = min(hint.After, retryAfterMax)
	}
	return delay
}

// waitRetry waits for delay or until ctx ends, reporting whether the wait finished.
func waitRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
