package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTophRequestHeaders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version string
		wantUA  string
	}{
		{name: "release", version: "0.12.0", wantUA: fmt.Sprintf("printd/0.12.0 (%s; %s)", runtime.GOOS, runtime.GOARCH)},
		{name: "development build", version: "", wantUA: fmt.Sprintf("printd/dev (%s; %s)", runtime.GOOS, runtime.GOARCH)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orig := version
			version = tc.version
			t.Cleanup(func() { version = orig })

			var got *http.Request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r
				w.WriteHeader(http.StatusNotFound)
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"

			_, err := getNextPrint(context.Background(), cfg)
			var perr noNextPrintError
			require.ErrorAs(t, err, &perr)

			require.NotNil(t, got)
			assert.Equal(t, "/api/printd/contests/6502f105025832238e865526/next_print", got.URL.Path)
			assert.Equal(t, "Printd keyboardcat", got.Header.Get("Authorization"))
			assert.Equal(t, printdID, got.Header.Get("Printd-ID"))
			assert.Len(t, got.Header.Get("Printd-ID"), 20)
			assert.Equal(t, tc.wantUA, got.Header.Get("User-Agent"))
		})
	}
}
