package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"sync/atomic"
)

// counters holds running totals since Printd started, reported to Toph with the pulse when telemetry is on. Totals rather than increments, so a lost pulse loses nothing.
var counters struct {
	tophErrors  atomic.Int64 // Requests to Toph that couldn't reach it or got a 5xx answer.
	doneRetries atomic.Int64 // mark_done requests retried.
}

// doTophRequest sends req to Toph, counting it in counters.tophErrors when Toph can't be reached or answers with a server error.
func doTophRequest(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode >= 500 {
		counters.tophErrors.Add(1)
	}
	return resp, err
}

// pulseSettings holds the settings reported with the pulse.
type pulseSettings struct {
	PageSize    PageSize    `json:"pageSize"`
	PrintHelper PrintHelper `json:"printHelper,omitempty"` // Windows only.
	RoomsMode   string      `json:"roomsMode"`             // "none", "rooms" or "prefix".
}

// pulseCounters holds the counters reported with the pulse.
type pulseCounters struct {
	TophErrors  int64 `json:"tophErrors"`
	DoneRetries int64 `json:"doneRetries"`
}

// pulseBody returns the body of a pulse: the settings and counters when cfg has telemetry on, and nil otherwise.
func pulseBody(cfg Config) (io.Reader, error) {
	if !cfg.Printd.Telemetry {
		return nil, nil
	}
	settings := pulseSettings{
		PageSize:  cfg.Printer.PageSize,
		RoomsMode: "none",
	}
	if runtime.GOOS == "windows" {
		settings.PrintHelper = cfg.Windows.PrintHelper
	}
	if len(cfg.Scope.Rooms) > 0 {
		settings.RoomsMode = "rooms"
	} else if cfg.Scope.RoomPrefix != "" {
		settings.RoomsMode = "prefix"
	}
	b, err := json.Marshal(struct {
		Settings pulseSettings `json:"settings"`
		Counters pulseCounters `json:"counters"`
	}{
		Settings: settings,
		Counters: pulseCounters{
			TophErrors:  counters.tophErrors.Load(),
			DoneRetries: counters.doneRetries.Load(),
		},
	})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}
