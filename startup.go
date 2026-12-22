package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/FurqanSoftware/pog"
)

// startupError is a check that stops Printd from starting. Code is the fixed code reported to Toph, and the message is what Printd shows.
type startupError struct {
	code string
	msg  string
}

func (e startupError) Error() string {
	return e.msg
}

// startupReportBudget is how long Printd keeps retrying a startup failure report before exiting.
const startupReportBudget = 10 * time.Second

// startupChecks resolves the print helper and checks the dependencies and the printer, returning a startupError if Printd can't start.
func startupChecks(cfg *Config) error {
	err := resolvePrintHelper(cfg)
	if err != nil {
		return err
	}
	err = checkDependencies(*cfg)
	if err != nil {
		return err
	}
	return printerCheckError(cfg.Printer.Name, checkPrinter(*cfg))
}

// printerCheckError turns err from checkPrinter for the printer named name, empty for the default printer, into a startupError when no such printer exists. Other errors are ignored, as the printer may still work.
func printerCheckError(name string, err error) error {
	if !errors.Is(err, errPrinterNotExist) {
		return nil
	}
	if name != "" {
		return startupError{"printer_not_found", fmt.Sprintf("Printer %s does not exist", name)}
	}
	return startupError{"no_printer", "No printer exists"}
}

// reportStartupError reports err to Toph, retrying for up to startupReportBudget, when it is a startupError and cfg has telemetry on. It only logs when the report fails, since Printd exits next either way.
func reportStartupError(ctx context.Context, cfg Config, err error, delay time.Duration) {
	var serr startupError
	if !errors.As(err, &serr) || !cfg.Printd.Telemetry {
		return
	}
	rerr := retryWithin(retryPolicy{
		Deadline:  time.Now().Add(startupReportBudget),
		Delay:     delay,
		MaxDelay:  maxRetryDelay,
		Retryable: func(err error) bool { return errors.As(err, &retryableError{}) },
	}, func() error {
		return reportStartupFailure(ctx, cfg, serr.code)
	})
	if rerr != nil {
		pog.Warnln("Could not report the startup failure to Toph:", rerr)
	}
}

// reportStartupFailure tells Toph that this Printd run could not start, with error code.
func reportStartupFailure(ctx context.Context, cfg Config, code string) error {
	body, err := json.Marshal(struct {
		Code string `json:"code"`
	}{code})
	if err != nil {
		return err
	}
	req, err := newTophRequest(ctx, cfg, "POST", "/api/printd/contests/"+cfg.Toph.ContestID+"/startup_failed", bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := doTophRequest(req)
	if err != nil {
		return retryableError{tophError{"Could not reach Toph", err}}
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusForbidden:
		return tophError{"Could not report startup failure", errInvalidToken}
	case resp.StatusCode >= 500:
		return retryableError{tophError{fmt.Sprintf("Unexpected response from Toph: %s", resp.Status), nil}}
	default:
		return tophError{fmt.Sprintf("Unexpected response from Toph: %s", resp.Status), nil}
	}
}
