package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
)

func printPDF(cfg Config, name string) error {
	args := []string{}
	if cfg.Printer.Name != "" {
		args = append(args, "-P", cfg.Printer.Name)
	}
	args = append(args, name)
	cmd := exec.Command("lpr", args...)
	_, err := cmd.Output()
	if err != nil {
		var exiterr *exec.ExitError
		if errors.As(err, &exiterr) {
			if exiterr.ExitCode() == 1 && bytes.HasPrefix(exiterr.Stderr, []byte("lpr: Error - No default destination.")) {
				return printDispatchError{error: errNoDefaultPrinter}
			}
			return printDispatchError{fmt.Errorf("%w: %s", err, ellipsize(string(exiterr.Stderr), 50, "..."))}
		}
		return printDispatchError{err}
	}
	return nil
}

func checkDependencies(cfg Config) error {
	_, err := exec.LookPath("lpr")
	if err != nil {
		return startupError{"helper_missing", "Missing dependency: could not find lpr"}
	}
	return nil
}

func resolvePrintHelper(cfg *Config) error {
	return nil
}

func logPlatformConfigSummary(cfg Config) {}

func checkPrinter(cfg Config) error {
	cmd := exec.Command("lpstat", "-p")
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Split(bufio.ScanLines)
	for sc.Scan() {
		line := sc.Bytes()
		fields := bytes.Fields(line)
		if len(fields) < 2 || !bytes.Equal(fields[0], []byte("printer")) {
			continue
		}
		if cfg.Printer.Name == "" {
			return nil
		}
		if bytes.Equal(fields[1], []byte(cfg.Printer.Name)) {
			return nil
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return errPrinterNotExist
}
