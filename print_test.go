package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPrintErrorCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{name: "no default printer", err: printDispatchError{errNoDefaultPrinter}, want: "no_default_printer"},
		{name: "lpr not on PATH", err: printDispatchError{&exec.Error{Name: "lpr", Err: exec.ErrNotFound}}, want: "helper_missing"},
		{name: "helper file missing", err: printDispatchError{&fs.PathError{Op: "fork/exec", Path: `.\SumatraPDF.exe`, Err: fs.ErrNotExist}}, want: "helper_missing"},
		{name: "helper failed", err: printDispatchError{fmt.Errorf("exit status 1: printer jammed")}, want: "dispatch"},
		{name: "PDF build", err: pdfBuildError{errors.New("font missing")}, want: "pdf_build"},
		{name: "temp file missing", err: pdfBuildError{&fs.PathError{Op: "open", Path: "/tmp/printd.pdf", Err: fs.ErrNotExist}}, want: "pdf_build"},
		{name: "other", err: errors.New("something else"), want: "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, printErrorCode(tc.err))
		})
	}
}

func TestMarkPrintFailed(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		wantStatus   string
		retryable    bool
		invalidToken bool
		notClaimed   bool
	}{
		{name: "queued again", status: http.StatusOK, body: `{"status":"Queued"}`, wantStatus: "Queued"},
		{name: "failed", status: http.StatusOK, body: `{"status":"Failed"}`, wantStatus: "Failed"},
		{name: "unreadable answer", status: http.StatusOK, body: `<html>`, wantStatus: ""},
		{name: "forbidden", status: http.StatusForbidden, invalidToken: true},
		{name: "not claimed", status: http.StatusConflict, notClaimed: true},
		{name: "server error", status: http.StatusInternalServerError, retryable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "POST", r.Method)
				assert.Equal(t, "/api/printd/prints/6502f46b17592a5a9e870928/mark_failed", r.URL.Path)
				assert.Equal(t, printdID, r.Header.Get("Printd-ID"))
				var body struct {
					Code string `json:"code"`
				}
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, "dispatch", body.Code)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"

			status, err := markPrintFailed(context.Background(), cfg, Print{ID: "6502f46b17592a5a9e870928"}, "dispatch")
			assert.Equal(t, tc.wantStatus, status)
			if tc.status == http.StatusOK {
				assert.NoError(t, err)
				return
			}
			assert.Error(t, err)
			assert.Equal(t, tc.retryable, errors.As(err, &retryableError{}), "retryable")
			assert.Equal(t, tc.invalidToken, errors.Is(err, errInvalidToken), "invalid token")
			assert.Equal(t, tc.notClaimed, errors.As(err, &printNotClaimedError{}), "not claimed")
		})
	}
}

func TestGetNextPrintForbidden(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Forbidden", http.StatusForbidden)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	_, err := getNextPrint(context.Background(), cfg)
	assert.Error(t, err)

	var terr tophError
	assert.True(t, errors.As(err, &terr))
	assert.ErrorIs(t, err, errInvalidToken)
	assert.False(t, errors.As(err, &retryableError{}))
}

func TestGetNextPrintServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	_, err := getNextPrint(context.Background(), cfg)
	assert.Error(t, err)

	// 503 response body is not valid JSON, so it should fail at decode and be retryable.
	assert.True(t, errors.As(err, &retryableError{}))
}

func TestGetNextPrintContextCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Should never reach here.
		t.Fatal("request should not have been made")
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := getNextPrint(ctx, cfg)
	assert.Error(t, err)
	assert.True(t, errors.As(err, &retryableError{}))
}

func TestGetNextPrintNotFoundContestLocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Toph-Contest-Locked", "1")
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	_, err := getNextPrint(context.Background(), cfg)
	assert.Error(t, err)

	var perr noNextPrintError
	assert.True(t, errors.As(err, &perr))
	assert.True(t, perr.contestLocked)
}

func TestGetNextPrintNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	_, err := getNextPrint(context.Background(), cfg)
	assert.Error(t, err)

	var perr noNextPrintError
	assert.True(t, errors.As(err, &perr))
	assert.False(t, perr.contestLocked)
}

func TestGetNextPrintRoomFiltering(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rooms := r.URL.Query()["rooms"]
		assert.Equal(t, []string{"A", "B"}, rooms)
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"
	cfg.Scope.Rooms = []string{"A", "B"}

	getNextPrint(context.Background(), cfg)
}

func TestGetNextPrintRoomPrefix(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "LAB", r.URL.Query().Get("roomprefix"))
		assert.Empty(t, r.URL.Query()["rooms"])
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"
	cfg.Scope.RoomPrefix = "LAB"

	getNextPrint(context.Background(), cfg)
}

func TestGetNextPrintAuthorizationHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Printd keyboardcat", r.Header.Get("Authorization"))
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	getNextPrint(context.Background(), cfg)
}

func TestMarkPrintDonePayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "Printd keyboardcat", r.Header.Get("Authorization"))
		assert.Equal(t, "/api/printd/prints/6502f46b17592a5a9e870928/mark_done", r.URL.Path)
		assert.Empty(t, r.URL.RawQuery, "mark_done takes the contest from the print")
		assert.Equal(t, printdID, r.Header.Get("Printd-ID"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var done Done
		err := json.NewDecoder(r.Body).Decode(&done)
		assert.NoError(t, err)
		assert.Equal(t, 3, done.PageCount)
		assert.Equal(t, 1, done.PageSkipped)

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = "keyboardcat"
	cfg.Toph.ContestID = "6502f105025832238e865526"

	pr := Print{ID: "6502f46b17592a5a9e870928"}
	pdf := PDF{PageCount: 3, PageSkipped: 1}

	err := markPrintDone(context.Background(), cfg, pr, pdf)
	assert.NoError(t, err)
}

func TestMarkPrintDoneTimings(t *testing.T) {
	for _, telemetry := range []bool{true, false} {
		t.Run(map[bool]string{true: "telemetry on", false: "telemetry off"}[telemetry], func(t *testing.T) {
			var body map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"
			cfg.Printd.Telemetry = telemetry

			pdf := PDF{PageCount: 3, BuildTime: 120 * time.Millisecond, DispatchTime: 2500 * time.Millisecond}
			err := markPrintDone(context.Background(), cfg, Print{ID: "6502f46b17592a5a9e870928"}, pdf)
			assert.NoError(t, err)

			assert.EqualValues(t, 3, body["pageCount"])
			if telemetry {
				assert.EqualValues(t, 120, body["buildMs"])
				assert.EqualValues(t, 2500, body["dispatchMs"])
			} else {
				assert.NotContains(t, body, "buildMs")
				assert.NotContains(t, body, "dispatchMs")
			}
		})
	}
}

func TestMarkPrintDoneStatus(t *testing.T) {
	for _, tc := range []struct {
		status       int
		wantErr      bool
		retryable    bool
		invalidToken bool
		notClaimed   bool
	}{
		{status: http.StatusOK},
		{status: http.StatusNoContent},
		{status: http.StatusForbidden, wantErr: true, invalidToken: true},
		{status: http.StatusConflict, wantErr: true, notClaimed: true},
		{status: http.StatusInternalServerError, wantErr: true, retryable: true},
		{status: http.StatusBadGateway, wantErr: true, retryable: true},
		{status: http.StatusNotFound, wantErr: true, retryable: true},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"

			err := markPrintDone(context.Background(), cfg, Print{ID: "6502f46b17592a5a9e870928"}, PDF{PageCount: 1})
			if !tc.wantErr {
				assert.NoError(t, err)
				return
			}
			assert.Error(t, err)
			assert.Equal(t, tc.retryable, errors.As(err, &retryableError{}), "retryable")
			assert.Equal(t, tc.invalidToken, errors.Is(err, errInvalidToken), "invalid token")
			assert.Equal(t, tc.notClaimed, errors.As(err, &printNotClaimedError{}), "not claimed")
		})
	}
}

func TestRunPrintJobTempFile(t *testing.T) {
	cfg := Config{}
	cfg.initDefaults()
	cfg.Printd.KeepPDF = false
	cfg.Debug.DontPrint = true

	pr := Print{
		ID:        "6502f46b17592a5a9e870928",
		Header:    "Test Print",
		Content:   "Hello, World!",
		PageLimit: -1,
	}

	pdf, err := runPrintJob(context.Background(), cfg, pr)
	assert.NoError(t, err)
	assert.Equal(t, 1, pdf.PageCount)
	assert.Positive(t, pdf.BuildTime, "the build is timed")
	assert.Zero(t, pdf.DispatchTime, "nothing is dispatched with DontPrint")

	// PDF should not exist in CWD when KeepPDF is false.
	assert.NoFileExists(t, "6502f46b17592a5a9e870928.pdf")
}

func TestRunPrintJobKeepPDF(t *testing.T) {
	t.Cleanup(func() { os.Remove("6502f9bf92c75c2f7874698e.pdf") })

	cfg := Config{}
	cfg.initDefaults()
	cfg.Printd.KeepPDF = true
	cfg.Debug.DontPrint = true

	pr := Print{
		ID:        "6502f9bf92c75c2f7874698e",
		Header:    "Test Print",
		Content:   "Hello, World!",
		PageLimit: -1,
	}

	pdf, err := runPrintJob(context.Background(), cfg, pr)
	assert.NoError(t, err)
	assert.Equal(t, 1, pdf.PageCount)

	assert.FileExists(t, "6502f9bf92c75c2f7874698e.pdf")
}
