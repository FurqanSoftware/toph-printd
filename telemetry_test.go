package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pulseJSON is the pulse body as Toph reads it.
type pulseJSON struct {
	Settings struct {
		PageSize    string `json:"pageSize"`
		PrintHelper string `json:"printHelper"`
		RoomsMode   string `json:"roomsMode"`
	} `json:"settings"`
	Counters struct {
		TophErrors  int64 `json:"tophErrors"`
		DoneRetries int64 `json:"doneRetries"`
	} `json:"counters"`
}

func TestPulseBody(t *testing.T) {
	counters.tophErrors.Store(3)
	counters.doneRetries.Store(2)
	t.Cleanup(func() {
		counters.tophErrors.Store(0)
		counters.doneRetries.Store(0)
	})

	for _, tc := range []struct {
		name       string
		rooms      []string
		roomPrefix string
		wantRooms  string
	}{
		{name: "all rooms", wantRooms: "none"},
		{name: "selected rooms", rooms: []string{"A", "B"}, wantRooms: "rooms"},
		{name: "rooms by prefix", roomPrefix: "Lab", wantRooms: "prefix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{}
			cfg.initDefaults()
			cfg.Printer.PageSize = PageLetter
			cfg.Printer.Name = "HP LaserJet Room 4"
			cfg.Scope.Rooms = tc.rooms
			cfg.Scope.RoomPrefix = tc.roomPrefix

			r, err := pulseBody(cfg)
			require.NoError(t, err)
			require.NotNil(t, r)
			b, err := io.ReadAll(r)
			require.NoError(t, err)

			var got pulseJSON
			require.NoError(t, json.Unmarshal(b, &got))
			assert.Equal(t, "letter", got.Settings.PageSize)
			assert.Equal(t, tc.wantRooms, got.Settings.RoomsMode)
			if runtime.GOOS == "windows" {
				assert.Equal(t, string(cfg.Windows.PrintHelper), got.Settings.PrintHelper)
			} else {
				assert.Empty(t, got.Settings.PrintHelper, "only Windows has a print helper")
			}
			assert.EqualValues(t, 3, got.Counters.TophErrors)
			assert.EqualValues(t, 2, got.Counters.DoneRetries)
			assert.NotContains(t, string(b), "HP LaserJet", "printer names are never sent")
			assert.NotContains(t, string(b), "Lab", "room names are never sent")
		})
	}

	t.Run("telemetry off", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Printd.Telemetry = false
		r, err := pulseBody(cfg)
		require.NoError(t, err)
		assert.Nil(t, r)
	})
}

func TestDoTophRequestCountsErrors(t *testing.T) {
	t.Cleanup(func() { counters.tophErrors.Store(0) })

	for _, tc := range []struct {
		status int
		want   int64
	}{
		{status: http.StatusOK, want: 0},
		{status: http.StatusNotFound, want: 0},
		{status: http.StatusConflict, want: 0},
		{status: http.StatusInternalServerError, want: 1},
		{status: http.StatusBadGateway, want: 1},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			counters.tophErrors.Store(0)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			req, err := http.NewRequest("GET", srv.URL, nil)
			require.NoError(t, err)
			resp, err := doTophRequest(req)
			require.NoError(t, err)
			resp.Body.Close()
			assert.Equal(t, tc.want, counters.tophErrors.Load())
		})
	}

	t.Run("unreachable", func(t *testing.T) {
		counters.tophErrors.Store(0)
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()

		req, err := http.NewRequest("GET", srv.URL, nil)
		require.NoError(t, err)
		_, err = doTophRequest(req)
		assert.Error(t, err)
		assert.EqualValues(t, 1, counters.tophErrors.Load())
	})
}

func TestPulseLoopSendsBody(t *testing.T) {
	for _, telemetry := range []bool{true, false} {
		t.Run(map[bool]string{true: "telemetry on", false: "telemetry off"}[telemetry], func(t *testing.T) {
			bodies := make(chan []byte, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/api/printd/pulse", r.URL.Path)
				assert.Equal(t, printdID, r.Header.Get("Printd-ID"))
				b, _ := io.ReadAll(r.Body)
				select {
				case bodies <- b:
				default:
				}
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"
			cfg.Printd.Telemetry = telemetry

			exitch := make(chan struct{})
			done := make(chan struct{})
			go func() {
				defer close(done)
				pulseLoop(context.Background(), cfg, exitch)
			}()

			var b []byte
			select {
			case b = <-bodies:
			case <-time.After(5 * time.Second):
				t.Fatal("no pulse sent")
			}
			close(exitch)
			<-done

			if !telemetry {
				assert.Empty(t, b)
				return
			}
			var got pulseJSON
			require.NoError(t, json.Unmarshal(b, &got))
			assert.Equal(t, "A4", got.Settings.PageSize)
		})
	}
}
