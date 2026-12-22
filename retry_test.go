package main

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var (
	errTestRetryable = errors.New("retryable")
	errTestFatal     = errors.New("fatal")
)

// testRetryPolicy returns a policy with short delays that retries errTestRetryable until budget from now, recording the errors passed to OnRetry in onRetry.
func testRetryPolicy(budget time.Duration, exitCh <-chan struct{}, onRetry *[]error) retryPolicy {
	return retryPolicy{
		Deadline:  time.Now().Add(budget),
		Delay:     5 * time.Millisecond,
		MaxDelay:  20 * time.Millisecond,
		Retryable: func(err error) bool { return errors.Is(err, errTestRetryable) },
		OnRetry:   func(err error) { *onRetry = append(*onRetry, err) },
		ExitCh:    exitCh,
	}
}

// failing returns a function that fails with errs in turn, then succeeds, counting its calls in n.
func failing(n *int, errs ...error) func() error {
	return func() error {
		*n++
		if *n <= len(errs) {
			return errs[*n-1]
		}
		return nil
	}
}

func TestRetryWithinSucceeds(t *testing.T) {
	var n int
	var retried []error
	err := retryWithin(testRetryPolicy(time.Second, nil, &retried), failing(&n, errTestRetryable, errTestRetryable))
	assert.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, []error{errTestRetryable, errTestRetryable}, retried)
}

func TestRetryWithinStopsOnFatal(t *testing.T) {
	var n int
	var retried []error
	err := retryWithin(testRetryPolicy(time.Second, nil, &retried), failing(&n, errTestRetryable, errTestFatal, errTestRetryable))
	assert.ErrorIs(t, err, errTestFatal)
	assert.Equal(t, 2, n)
}

func TestRetryWithinExpires(t *testing.T) {
	var n int
	var retried []error
	start := time.Now()
	err := retryWithin(testRetryPolicy(100*time.Millisecond, nil, &retried), func() error {
		n++
		return errTestRetryable
	})
	assert.ErrorIs(t, err, errRetryExpired)
	assert.Greater(t, n, 2, "retried until the deadline")
	assert.Less(t, time.Since(start), 200*time.Millisecond, "no try starts after the deadline")
}

func TestRetryWithinTriesOnceAfterDeadline(t *testing.T) {
	var n int
	var retried []error
	err := retryWithin(testRetryPolicy(-time.Minute, nil, &retried), failing(&n))
	assert.NoError(t, err)
	assert.Equal(t, 1, n, "a call whose deadline has passed is still tried once")
}

func TestRetryWithinExitInterruptsWait(t *testing.T) {
	exitCh := make(chan struct{})
	var n int
	var retried []error
	p := testRetryPolicy(time.Hour, exitCh, &retried)
	p.Delay = time.Minute
	p.MaxDelay = time.Minute
	start := time.Now()
	err := retryWithin(p, func() error {
		n++
		close(exitCh)
		return errTestRetryable
	})
	assert.ErrorIs(t, err, errExiting)
	assert.Equal(t, 1, n)
	assert.Less(t, time.Since(start), time.Second, "exiting doesn't wait out the delay")
}

func TestRetryWithinTriesWhenAlreadyExiting(t *testing.T) {
	exitCh := make(chan struct{})
	close(exitCh)
	var n int
	var retried []error
	err := retryWithin(testRetryPolicy(time.Minute, exitCh, &retried), failing(&n))
	assert.NoError(t, err)
	assert.Equal(t, 1, n, "a call made while exiting is still tried")
}
