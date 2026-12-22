package main

import (
	"errors"
	"time"
)

var (
	// errRetryExpired is returned by retryWithin when the next try would fall after its deadline.
	errRetryExpired = errors.New("gave up retrying before the deadline")

	// errExiting is returned by retryWithin when Printd exits while waiting to retry.
	errExiting = errors.New("exiting")
)

// retryPolicy says how retryWithin retries a call.
type retryPolicy struct {
	Deadline  time.Time        // No try starts after this.
	Delay     time.Duration    // Wait before the first retry. It doubles after each retry, up to MaxDelay.
	MaxDelay  time.Duration    // Longest wait between tries.
	Retryable func(error) bool // Whether a failed try is retried.
	OnRetry   func(err error)  // Called before each wait, with the error of the try that failed. Optional.
	ExitCh    <-chan struct{}  // Closed when Printd exits.
}

// retryWithin calls fn until it succeeds or fails with an error p.Retryable rejects, and returns that result. fn is always called at least once. Between tries it waits with backoff. It returns errRetryExpired when the next try would start after p.Deadline, and errExiting when p.ExitCh is closed while waiting. A try in progress is never cut short.
func retryWithin(p retryPolicy, fn func() error) error {
	delay := p.Delay
	for {
		err := fn()
		if err == nil || !p.Retryable(err) {
			return err
		}
		if time.Now().Add(delay).After(p.Deadline) {
			return errRetryExpired
		}
		if p.OnRetry != nil {
			p.OnRetry(err)
		}
		select {
		case <-p.ExitCh:
			return errExiting
		case <-time.After(delay):
		}
		delay = min(delay*2, p.MaxDelay)
	}
}
