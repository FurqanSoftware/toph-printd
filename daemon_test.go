package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/FurqanSoftware/pog"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestDaemon(t *testing.T) {
	doneids, aborterr := testDaemon(t, "ZnZ0eW81bWw1NjMzc2dlYjI5azVuNThleDVzYjZ1aG8=", "6502f105025832238e865526", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6502f46b17592a5a9e870928",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			print: &Print{
				ID:        "6502f9bf92c75c2f7874698e",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
	}))

	assert.NoError(t, aborterr)

	assert.FileExists(t, "6502f46b17592a5a9e870928.pdf")
	assert.FileExists(t, "6502f9bf92c75c2f7874698e.pdf")

	assert.Equal(t, []string{
		"6502f46b17592a5a9e870928",
		"6502f9bf92c75c2f7874698e",
	}, doneids)
}

func TestDaemonEmptyHeader(t *testing.T) {
	doneids, aborterr := testDaemon(t, "dGlsa2c0em5lOG4waTl3MTl1d2prejVldmk5cGIycTU=", "6502fee52e058f9990cc5c6e", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6502fec79eed503a402e0b59",
				Header:    "",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
	}))

	assert.NoError(t, aborterr)

	assert.FileExists(t, "6502fec79eed503a402e0b59.pdf")

	assert.Equal(t, []string{
		"6502fec79eed503a402e0b59",
	}, doneids)
}

func TestDaemonEmptyContent(t *testing.T) {
	doneids, aborterr := testDaemon(t, "bWJocHBqMXA1aHRxbHpmMWo2bnNvYmhmcmVpYXlvdGQ=", "6502fee1c7bb2bf7288be9c7", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6502fecc74093fd44c060e11",
				Header:    "Keyboard Cat",
				Content:   "",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
	}))

	assert.NoError(t, aborterr)

	assert.FileExists(t, "6502fecc74093fd44c060e11.pdf")

	assert.Equal(t, []string{
		"6502fecc74093fd44c060e11",
	}, doneids)
}

func TestDaemonBreak(t *testing.T) {
	doneids, aborterr := testDaemon(t, "em95bHBmMTduM25wcDJyeTVucGd1bDI3MXB1d2V6ODM=", "6502fedddafbfc6ac0f20876", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6502fed2ee36d5244aade158",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{},
		{
			print: &Print{
				ID:        "6502fed88ea6c9620b82bf5a",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
	}))

	assert.NoError(t, aborterr)

	assert.FileExists(t, "6502fed2ee36d5244aade158.pdf")
	assert.FileExists(t, "6502fed88ea6c9620b82bf5a.pdf")

	assert.Equal(t, []string{
		"6502fed2ee36d5244aade158",
		"6502fed88ea6c9620b82bf5a",
	}, doneids)
}

func TestDaemonEmpty(t *testing.T) {
	doneids, aborterr := testDaemon(t, "ZWV5aTFwc3hjNnc2c2NlZG13MHpreHUzaDc3cXhyMmg=", "6503070f91fb17000cc2e5b9", NewQueue([]Frame{}))

	assert.NoError(t, aborterr)

	assert.Equal(t, []string{}, doneids)
}

func TestDaemonLocked(t *testing.T) {
	doneids, aborterr := testDaemon(t, "bTZwamc4bzA0MXozMXRvcDFpaTVyZmh6NHFuM3phdGY=", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a70",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dff9fe",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}))

	assert.ErrorIs(t, aborterr, noNextPrintError{contestLocked: true})

	assert.FileExists(t, "6503554aad610a1d499e9a70.pdf")
	assert.FileExists(t, "65035545d32aebbef6dff9fe.pdf")

	assert.Equal(t, []string{
		"6503554aad610a1d499e9a70",
		"65035545d32aebbef6dff9fe",
	}, doneids)
}

func TestDaemonDoneNotClaimed(t *testing.T) {
	doneids, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a71",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			doneStatus: http.StatusConflict,
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dff9ff",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}))

	assert.ErrorIs(t, aborterr, noNextPrintError{contestLocked: true}, "a print another server took over doesn't stop the daemon")
	assert.Equal(t, []string{
		"6503554aad610a1d499e9a71",
		"65035545d32aebbef6dff9ff",
	}, doneids, "mark_done is not retried after a conflict")
}

func TestDaemonDoneForbidden(t *testing.T) {
	_, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a72",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			doneStatus: http.StatusForbidden,
		},
	}))

	assert.ErrorIs(t, aborterr, errInvalidToken)
}

func TestDaemonPrintFailed(t *testing.T) {
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a76",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr: printDispatchError{errNoDefaultPrinter},
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dffa01",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:   pdfBuildError{errors.New("font missing")},
			failStatus: "Failed",
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dffa02",
				Header:    "Test Print 3",
				Content:   "Jumps over the lazy dog.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(time.Minute))

	assert.ErrorIs(t, res.aborterr, noNextPrintError{contestLocked: true}, "a failed print doesn't stop the daemon")
	assert.Equal(t, map[string]string{
		"6503554aad610a1d499e9a76": "no_default_printer",
		"65035545d32aebbef6dffa01": "pdf_build",
	}, res.failed)
	assert.Equal(t, []string{"65035545d32aebbef6dffa02"}, res.doneids, "only the print that printed is marked done")
}

func TestDaemonNextForbidden(t *testing.T) {
	doneids, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a77",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			nextStatus: http.StatusForbidden,
		},
	}))

	assert.ErrorIs(t, aborterr, errInvalidToken, "a rejected token stops the daemon")
	assert.Equal(t, []string{"6503554aad610a1d499e9a77"}, doneids)
}

func TestDaemonNextServerError(t *testing.T) {
	doneids, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			nextStatus: http.StatusInternalServerError,
		},
		{
			nextStatus: http.StatusServiceUnavailable,
		},
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a78",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(time.Minute))

	assert.ErrorIs(t, aborterr, noNextPrintError{contestLocked: true}, "server errors from next_print don't stop the daemon")
	assert.Equal(t, []string{"6503554aad610a1d499e9a78"}, doneids)
}

func TestDaemonFailNotClaimed(t *testing.T) {
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a79",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:       printDispatchError{errNoDefaultPrinter},
			failHTTPStatus: http.StatusConflict,
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dffa03",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(time.Minute))

	assert.ErrorIs(t, res.aborterr, noNextPrintError{contestLocked: true}, "a print another server took over doesn't stop the daemon")
	assert.Equal(t, []string{"6503554aad610a1d499e9a79"}, res.failedids, "mark_failed is not retried after a conflict")
	assert.Equal(t, []string{"65035545d32aebbef6dffa03"}, res.doneids)
}

func TestDaemonFailForbidden(t *testing.T) {
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a7a",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:       printDispatchError{errNoDefaultPrinter},
			failHTTPStatus: http.StatusForbidden,
		},
	}))

	assert.ErrorIs(t, res.aborterr, errInvalidToken, "a rejected token stops the daemon")
	assert.Equal(t, []string{"6503554aad610a1d499e9a7a"}, res.failedids, "mark_failed is not retried after a rejected token")
}

func TestDaemonFailRetried(t *testing.T) {
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a7b",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:     printDispatchError{errNoDefaultPrinter},
			failFailures: 2,
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(time.Minute))

	assert.ErrorIs(t, res.aborterr, noNextPrintError{contestLocked: true})
	assert.Equal(t, []string{
		"6503554aad610a1d499e9a7b",
		"6503554aad610a1d499e9a7b",
		"6503554aad610a1d499e9a7b",
	}, res.failedids, "mark_failed is retried until it succeeds")
	assert.Equal(t, map[string]string{"6503554aad610a1d499e9a7b": "no_default_printer"}, res.failed)
}

func TestDaemonFailExpired(t *testing.T) {
	start := time.Now()
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a7c",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:     printDispatchError{errNoDefaultPrinter},
			failFailures: -1,
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dffa04",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(200*time.Millisecond))

	assert.ErrorIs(t, res.aborterr, noNextPrintError{contestLocked: true}, "giving up on one report doesn't stop the daemon")
	assert.Greater(t, len(res.failedids), 1, "mark_failed is retried until the budget runs out")
	assert.Equal(t, []string{"65035545d32aebbef6dffa04"}, res.doneids, "the next print is printed after giving up")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestDaemonFailExitInterruptsRetry(t *testing.T) {
	start := time.Now()
	res := testDaemonRun(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a7d",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			printErr:     printDispatchError{errNoDefaultPrinter},
			failFailures: -1,
		},
	}))

	assert.NoError(t, res.aborterr)
	assert.Less(t, time.Since(start), 5*time.Second, "exiting doesn't wait out the 4-minute mark_failed budget")
}

func TestErrorDelay(t *testing.T) {
	for _, tc := range []struct {
		delayError   time.Duration
		consecErrors int
		want         time.Duration
	}{
		{time.Second, 0, time.Second},
		{time.Second, 1, time.Second},
		{time.Second, 2, 2 * time.Second},
		{time.Second, 3, 4 * time.Second},
		{time.Second, 6, 32 * time.Second},
		{time.Second, 7, maxErrorDelay},
		{time.Second, 100, maxErrorDelay},
		{90 * time.Second, 1, 90 * time.Second},
		{90 * time.Second, 5, 90 * time.Second},
	} {
		d := Daemon{consecErrors: tc.consecErrors}
		d.cfg.Printd.DelayError = tc.delayError
		assert.Equal(t, tc.want, d.errorDelay(), "DelayError %s after %d errors", tc.delayError, tc.consecErrors)
	}
}

// quickMarkDone shortens the daemon's mark_done retries and error delay for tests.
func quickMarkDone(budget time.Duration) func(*Daemon) {
	return func(d *Daemon) {
		d.claimBudget = budget
		d.retryDelay = 5 * time.Millisecond
		d.cfg.Printd.DelayError = 10 * time.Millisecond
	}
}

func TestDaemonDoneRetried(t *testing.T) {
	counters.doneRetries.Store(0)
	counters.tophErrors.Store(0)
	t.Cleanup(func() {
		counters.doneRetries.Store(0)
		counters.tophErrors.Store(0)
	})

	doneids, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a73",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			doneFailures: 4,
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(time.Minute))

	assert.ErrorIs(t, aborterr, noNextPrintError{contestLocked: true})
	assert.Equal(t, []string{
		"6503554aad610a1d499e9a73",
		"6503554aad610a1d499e9a73",
		"6503554aad610a1d499e9a73",
		"6503554aad610a1d499e9a73",
		"6503554aad610a1d499e9a73",
	}, doneids, "mark_done is retried past the old limit of 3 tries until it succeeds")
	assert.EqualValues(t, 4, counters.doneRetries.Load(), "each retry is counted")
	assert.EqualValues(t, 4, counters.tophErrors.Load(), "each 500 is counted as a Toph error")
}

func TestDaemonDoneExpired(t *testing.T) {
	start := time.Now()
	doneids, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a74",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			doneFailures: -1,
		},
		{
			print: &Print{
				ID:        "65035545d32aebbef6dffa00",
				Header:    "Test Print 2",
				Content:   "The quick brown fox...",
				Status:    "Queued",
				PageLimit: -1,
			},
		},
		{
			contestLocked: true,
		},
	}), quickMarkDone(200*time.Millisecond))

	assert.ErrorIs(t, aborterr, noNextPrintError{contestLocked: true}, "giving up on one print doesn't stop the daemon")
	assert.Contains(t, doneids, "65035545d32aebbef6dffa00", "the next print is printed after giving up")
	assert.Greater(t, len(doneids), 3, "mark_done is retried until the budget runs out")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestDaemonDoneExitInterruptsRetry(t *testing.T) {
	start := time.Now()
	_, aborterr := testDaemon(t, "keyboardcat", "65035553170f1faf07aac1ad", NewQueue([]Frame{
		{
			print: &Print{
				ID:        "6503554aad610a1d499e9a75",
				Header:    "Test Print 1",
				Content:   "Lorem ipsum dolor.",
				Status:    "Queued",
				PageLimit: -1,
			},
			doneFailures: -1,
		},
	}))

	assert.NoError(t, aborterr)
	assert.Less(t, time.Since(start), 5*time.Second, "exiting doesn't wait out the 4-minute mark_done budget")
}

func testDaemon(t *testing.T, token, contestid string, queue *Queue, opts ...func(*Daemon)) (doneids []string, aborterr error) {
	res := testDaemonRun(t, token, contestid, queue, opts...)
	return res.doneids, res.aborterr
}

// daemonRun is what a test daemon reported to Toph and why it stopped.
type daemonRun struct {
	doneids   []string          // Prints marked done, once per mark_done request.
	failed    map[string]string // Error codes reported with mark_failed, by print ID.
	failedids []string          // Prints reported failed, once per mark_failed request.
	aborterr  error
}

// testDaemonRun runs a daemon against a fake Toph serving queue, and returns what it reported.
func testDaemonRun(t *testing.T, token, contestid string, queue *Queue, opts ...func(*Daemon)) (res daemonRun) {
	pog.InitDefault()

	for _, fr := range queue.frames {
		if fr.print != nil {
			t.Cleanup(func() { os.Remove(fr.print.ID + ".pdf") })
		}
	}

	r := mux.NewRouter()

	r.HandleFunc("/api/printd/contests/{contestID}/next_print", func(w http.ResponseWriter, r *http.Request) {
		assertTokenInRequest(t, r, token)
		fr := queue.Next()
		if fr != nil && fr.nextStatus != 0 {
			http.Error(w, http.StatusText(fr.nextStatus), fr.nextStatus)
			return
		}
		if fr == nil || fr.print == nil {
			if fr != nil && fr.contestLocked {
				w.Header().Set("Toph-Contest-Locked", "1")
			}
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		err := json.NewEncoder(w).Encode(fr.print)
		assert.NoError(t, err)
	})

	donestatus := map[string]int{}
	donefailures := map[string]int{}
	printerrs := map[string]error{}
	failstatus := map[string]string{}
	failhttpstatus := map[string]int{}
	failfailures := map[string]int{}
	for _, fr := range queue.frames {
		if fr.print != nil {
			donestatus[fr.print.ID] = fr.doneStatus
			donefailures[fr.print.ID] = fr.doneFailures
			printerrs[fr.print.ID] = fr.printErr
			failstatus[fr.print.ID] = fr.failStatus
			failhttpstatus[fr.print.ID] = fr.failHTTPStatus
			failfailures[fr.print.ID] = fr.failFailures
		}
	}

	res.failed = map[string]string{}
	res.failedids = []string{}
	r.NewRoute().
		Path("/api/printd/prints/{printID}/mark_failed").
		HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assertTokenInRequest(t, r, token)
			id := mux.Vars(r)["printID"]
			var body struct {
				Code string `json:"code"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			res.failed[id] = body.Code
			res.failedids = append(res.failedids, id)
			if n := failfailures[id]; n != 0 {
				if n > 0 {
					failfailures[id]--
				}
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if status := failhttpstatus[id]; status != 0 {
				w.WriteHeader(status)
				return
			}
			status := failstatus[id]
			if status == "" {
				status = "Queued"
			}
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"status": status}))
		})

	res.doneids = []string{}
	r.NewRoute().
		Path("/api/printd/prints/{printID}/mark_done").
		HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assertTokenInRequest(t, r, token)
			id := mux.Vars(r)["printID"]
			res.doneids = append(res.doneids, id)
			if n := donefailures[id]; n != 0 {
				if n > 0 {
					donefailures[id]--
				}
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if status := donestatus[id]; status != 0 {
				w.WriteHeader(status)
			}
		})

	srv := httptest.NewServer(r)

	ctx := context.Background()
	cfg := Config{}
	cfg.initDefaults()
	cfg.Toph.BaseURL = srv.URL
	cfg.Toph.Token = token
	cfg.Toph.ContestID = contestid
	cfg.Debug.DontPrint = true
	exitch := make(chan struct{})
	abortch := make(chan error, 1)
	stopped := make(chan struct{})
	wg := sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(stopped)
		d := Daemon{
			cfg:           cfg,
			exitCh:        exitch,
			abortCh:       abortch,
			pog:           pog.NewPogger(io.Discard, "", 0),
			delayNotFound: 125 * time.Millisecond,
			printJob: func(ctx context.Context, cfg Config, pr Print) (PDF, error) {
				if err := printerrs[pr.ID]; err != nil {
					return PDF{}, err
				}
				return runPrintJob(ctx, cfg, pr)
			},
		}
		for _, opt := range opts {
			opt(&d)
		}
		d.Loop(ctx)
	}()

	// A daemon that stops early leaves frames in the queue, which fails the test below instead of hanging it.
	select {
	case <-queue.emptyCh:
	case <-stopped:
	}

	close(exitch)

	wg.Wait()

	select {
	case res.aborterr = <-abortch:
	default:
	}

	assert.Empty(t, queue.frames)

	return res
}

func assertTokenInRequest(t *testing.T, r *http.Request, token string) {
	assert.Equal(t, fmt.Sprintf("Printd %s", token), r.Header.Get("Authorization"))
}

type Queue struct {
	frames  []Frame
	emptyCh chan struct{}
}

type Frame struct {
	print          *Print
	contestLocked  bool
	nextStatus     int    // Status next_print answers instead of serving the frame, when not zero.
	doneStatus     int    // Status mark_done answers for print, 200 when zero.
	doneFailures   int    // Times mark_done answers 500 before doneStatus, -1 for always.
	printErr       error  // Error the print job fails with, if any.
	failStatus     string // Status mark_failed answers with, "Queued" when empty.
	failHTTPStatus int    // HTTP status mark_failed answers for print, 200 when zero.
	failFailures   int    // Times mark_failed answers 500 before failHTTPStatus, -1 for always.
}

func NewQueue(frames []Frame) *Queue {
	q := &Queue{
		frames:  frames,
		emptyCh: make(chan struct{}),
	}
	if len(q.frames) == 0 {
		close(q.emptyCh)
	}
	return q
}

func (q *Queue) Next() *Frame {
	if len(q.frames) == 0 {
		return nil
	}
	fr := q.frames[0]
	q.frames = q.frames[1:]
	if len(q.frames) == 0 {
		close(q.emptyCh)
	}
	return &fr
}
