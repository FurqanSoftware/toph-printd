package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPrinterCheckError(t *testing.T) {
	for _, tc := range []struct {
		name     string
		printer  string
		err      error
		wantCode string
	}{
		{name: "named printer missing", printer: "HP LaserJet", err: errPrinterNotExist, wantCode: "printer_not_found"},
		{name: "no printer at all", err: errPrinterNotExist, wantCode: "no_printer"},
		{name: "printer found", printer: "HP LaserJet"},
		{name: "check failed", err: errors.New("lpstat: not found")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := printerCheckError(tc.printer, tc.err)
			if tc.wantCode == "" {
				assert.NoError(t, err)
				return
			}
			var serr startupError
			assert.ErrorAs(t, err, &serr)
			assert.Equal(t, tc.wantCode, serr.code)
		})
	}
	assert.EqualError(t, printerCheckError("HP LaserJet", errPrinterNotExist), "Printer HP LaserJet does not exist", "Printd still shows the printer name locally")
}

func TestReportStartupError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		telemetry bool
		err       error
		failures  int
		wantCodes []string
	}{
		{name: "reported", telemetry: true, err: startupError{"printer_not_found", "Printer HP LaserJet does not exist"}, wantCodes: []string{"printer_not_found"}},
		{name: "retried after a server error", telemetry: true, err: startupError{"no_printer", "No printer exists"}, failures: 1, wantCodes: []string{"no_printer", "no_printer"}},
		{name: "telemetry off", telemetry: false, err: startupError{"no_printer", "No printer exists"}},
		{name: "not a startup check", telemetry: true, err: errors.New("could not parse response")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var (
				mu       sync.Mutex
				codes    []string
				failures = tc.failures
			)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "POST", r.Method)
				assert.Equal(t, "/api/printd/contests/6502f105025832238e865526/startup_failed", r.URL.Path)
				assert.Equal(t, printdID, r.Header.Get("Printd-ID"))
				var body struct {
					Code string `json:"code"`
				}
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.NotContains(t, body.Code, "HP LaserJet", "printer names are never sent")
				mu.Lock()
				defer mu.Unlock()
				codes = append(codes, body.Code)
				if failures > 0 {
					failures--
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"
			cfg.Printd.Telemetry = tc.telemetry

			reportStartupError(context.Background(), cfg, tc.err, 5*time.Millisecond)

			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, tc.wantCodes, codes)
		})
	}
}
