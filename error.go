package main

import (
	"errors"
	"fmt"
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

// printNotClaimedError is returned when Toph refuses to mark a print done because this run no longer holds it, such as after its lease expired and another print server took it.
type printNotClaimedError struct{}

func (e printNotClaimedError) Error() string {
	return "print is no longer claimed by this print server"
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

var (
	errInvalidToken     = errors.New("invalid token")
	errPrinterNotExist  = errors.New("printer does not exist")
	errNoDefaultPrinter = errors.New("no default printer")
)
