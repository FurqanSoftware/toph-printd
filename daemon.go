package main

import (
	"context"
	"errors"
	"time"

	"github.com/FurqanSoftware/pog"
)

type Daemon struct {
	cfg           Config
	params        Parameters
	exitCh        chan struct{}
	abortCh       chan error
	pog           *pog.Pogger
	delayNotFound time.Duration

	// claimBudget and retryDelay override defaultClaimBudget and defaultRetryDelay when set.
	claimBudget time.Duration
	retryDelay  time.Duration

	// printJob overrides runPrintJob when set.
	printJob func(ctx context.Context, cfg Config, pr Print) (PDF, error)

	consecErrors int
}

const maxErrorDelay = 1 * time.Minute

const (
	// defaultClaimBudget is how long after claiming a print Printd keeps retrying reports about it to Toph. It stays under Toph's 5-minute print lease, after which Toph hands the print out again.
	defaultClaimBudget = 4 * time.Minute

	// defaultRetryDelay is the wait before the first retry of a report to Toph. It doubles after each retry, up to maxRetryDelay.
	defaultRetryDelay = 1 * time.Second

	maxRetryDelay = 30 * time.Second
)

func (d *Daemon) Loop(ctx context.Context) {
L:
	for {
		stop, delay := d.iter(ctx)
		if stop {
			break
		}

		select {
		case <-d.exitCh:
			break L
		case <-time.After(delay):
		}
	}
}

func (d *Daemon) iter(ctx context.Context) (stop bool, delay time.Duration) {
	pr, err := getNextPrint(ctx, d.cfg)
	claimedAt := time.Now()
	var terr tophError
	if errors.As(err, &terr) {
		d.pog.SetStatus(statusOffline)
		d.pog.Error(err)
		if !errors.As(err, &retryableError{}) {
			d.abortCh <- err
			return true, 0
		}
		d.consecErrors++
		return false, d.errorDelay()
	}
	var perr noNextPrintError
	if errors.As(err, &perr) {
		if perr.contestLocked {
			d.pog.Info("Contest is locked")
			d.abortCh <- err
			return true, 0
		}
		d.pog.SetStatus(statusReady)
		return false, d.delayNotFound
	}
	catch(err)

	d.pog.SetStatus(statusPrinting)

	d.pog.Infof("Printing %s", pr.ID)
	d.pog.Infof("∟ Header: %s", pr.Header)
	if pr.PageLimit != -1 {
		d.pog.Infof("∟ Limit: %d", pr.PageLimit)
	}
	printJob := d.printJob
	if printJob == nil {
		printJob = runPrintJob
	}
	pdf, err := printJob(ctx, d.cfg, pr)
	if err != nil {
		return d.fail(ctx, pr, err, claimedAt)
	}
	err = d.markDone(ctx, pr, pdf, claimedAt)
	switch {
	case errors.Is(err, errExiting):
		return true, 0
	case errors.As(err, &printNotClaimedError{}):
		d.pog.Warn("∟ Toph no longer had this print claimed by this server, so it may be printed again")
		d.consecErrors = 0
		return false, d.cfg.Printd.DelayAfter
	case errors.Is(err, errRetryExpired):
		d.pog.SetStatus(statusOffline)
		d.pog.Warn("∟ Could not tell Toph this print is done, so it may be printed again")
		d.consecErrors++
		return false, d.errorDelay()
	case errors.As(err, &terr):
		d.pog.SetStatus(statusOffline)
		d.pog.Error(err)
		if !errors.As(err, &retryableError{}) {
			d.abortCh <- err
			return true, 0
		}
		d.consecErrors++
		return false, d.errorDelay()
	}
	catch(err)
	d.consecErrors = 0
	if pdf.PageSkipped > 0 {
		d.pog.Infof("∟ Pages: %d (Skipped: %d)", pdf.PageCount, pdf.PageSkipped)
	} else {
		d.pog.Infof("∟ Pages: %d", pdf.PageCount)
	}
	d.pog.Info("∟ Done")

	return false, d.cfg.Printd.DelayAfter
}

// fail reports to Toph that pr, claimed at claimedAt, could not be printed because of printErr, and returns how long to wait before the next print. Toph decides whether to try it again. The wait grows with consecutive errors, so a broken printer doesn't use up a print's tries within seconds.
func (d *Daemon) fail(ctx context.Context, pr Print, printErr error, claimedAt time.Time) (stop bool, delay time.Duration) {
	code := printErrorCode(printErr)
	d.pog.Errorf("∟ Could not print: %s", printErr)

	var status string
	err := retryWithin(d.claimRetryPolicy(claimedAt, "report the failed print"), func() error {
		var err error
		status, err = markPrintFailed(ctx, d.cfg, pr, code)
		return err
	})
	var terr tophError
	switch {
	case errors.Is(err, errExiting):
		return true, 0
	case errors.As(err, &printNotClaimedError{}):
		d.pog.Warn("∟ Toph no longer had this print claimed by this server")
	case errors.Is(err, errRetryExpired):
		d.pog.SetStatus(statusOffline)
		d.pog.Warn("∟ Could not tell Toph this print failed, so Toph will try it again when its lease runs out")
	case errors.As(err, &terr) && !errors.As(err, &retryableError{}):
		d.pog.SetStatus(statusOffline)
		d.pog.Error(err)
		d.abortCh <- err
		return true, 0
	case err != nil:
		catch(err)
	case status == "Failed":
		d.pog.Warn("∟ Toph marked it as failed")
	case status == "Queued":
		d.pog.Info("∟ Toph will try it again")
	}
	d.consecErrors++
	return false, d.errorDelay()
}

// markDone tells Toph that pr, claimed at claimedAt, has been printed, retrying as claimRetryPolicy says and counting retries in counters.doneRetries.
func (d *Daemon) markDone(ctx context.Context, pr Print, pdf PDF, claimedAt time.Time) error {
	p := d.claimRetryPolicy(claimedAt, "mark print as done")
	onRetry := p.OnRetry
	p.OnRetry = func(err error) {
		counters.doneRetries.Add(1)
		onRetry(err)
	}
	return retryWithin(p, func() error {
		return markPrintDone(ctx, d.cfg, pr, pdf)
	})
}

// claimRetryPolicy returns how a report to Toph about a print claimed at claimedAt is retried: with backoff while Toph can't be reached or answers unexpectedly, until the claim budget runs out, showing Offline and logging that Printd couldn't do what.
func (d *Daemon) claimRetryPolicy(claimedAt time.Time, what string) retryPolicy {
	budget := d.claimBudget
	if budget == 0 {
		budget = defaultClaimBudget
	}
	delay := d.retryDelay
	if delay == 0 {
		delay = defaultRetryDelay
	}
	return retryPolicy{
		Deadline:  claimedAt.Add(budget),
		Delay:     delay,
		MaxDelay:  maxRetryDelay,
		Retryable: func(err error) bool { return errors.As(err, &retryableError{}) },
		OnRetry: func(err error) {
			d.pog.SetStatus(statusOffline)
			d.pog.Errorf("∟ Could not %s, retrying: %s", what, err)
		},
		ExitCh: d.exitCh,
	}
}

func (d *Daemon) errorDelay() time.Duration {
	cap := maxErrorDelay
	if d.cfg.Printd.DelayError > cap {
		cap = d.cfg.Printd.DelayError
	}
	delay := d.cfg.Printd.DelayError
	for i := 1; i < d.consecErrors; i++ {
		delay *= 2
		if delay >= cap {
			return cap
		}
	}
	return delay
}
