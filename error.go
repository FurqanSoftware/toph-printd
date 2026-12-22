package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
)

type tophError struct {
	msg string
	err error
}

func (e tophError) Error() string {
	if e.err == nil {
		return e.msg
	}
	return fmt.Sprintf("%s: %s", e.msg, e.err)
}

func (e tophError) Unwrap() error {
	return e.err
}

type retryableError struct {
	error
}

func (e retryableError) Unwrap() error {
	return e.error
}

type noNextPrintError struct {
	contestLocked bool
}

func (e noNextPrintError) Error() string {
	return "no next print available"
}

// printNotClaimedError is returned when Toph refuses to mark a print done or failed because this run no longer holds it, such as after its lease expired and another print server took it.
type printNotClaimedError struct{}

func (e printNotClaimedError) Error() string {
	return "print is no longer claimed by this print server"
}

// pdfBuildError is returned when Printd could not make the PDF for a print.
type pdfBuildError struct {
	error
}

func (e pdfBuildError) Unwrap() error {
	return e.error
}

func (e pdfBuildError) Error() string {
	return fmt.Sprintf("could not build PDF: %s", e.error.Error())
}

type printDispatchError struct {
	error
}

func (e printDispatchError) Unwrap() error {
	return e.error
}

func (e printDispatchError) Error() string {
	return fmt.Sprintf("could not dispatch print: %s", e.error.Error())
}

// printErrorCode returns the code Printd reports to Toph for err from a print job. Codes are fixed strings, so no printer names, paths or helper output leave the computer.
func printErrorCode(err error) string {
	switch {
	case errors.Is(err, errNoDefaultPrinter):
		return "no_default_printer"
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist) && errors.As(err, &printDispatchError{}):
		return "helper_missing"
	case errors.As(err, &printDispatchError{}):
		return "dispatch"
	case errors.As(err, &pdfBuildError{}):
		return "pdf_build"
	default:
		return "unknown"
	}
}

var (
	errInvalidToken     = errors.New("invalid token")
	errPrinterNotExist  = errors.New("printer does not exist")
	errNoDefaultPrinter = errors.New("no default printer")
)
