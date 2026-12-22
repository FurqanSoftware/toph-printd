package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
)

// newTophRequest returns a request to path on the Toph API, with the headers every Printd request carries: the token, this run's Printd-ID and a User-Agent naming the release and platform.
func newTophRequest(ctx context.Context, cfg Config, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, cfg.Toph.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Printd "+cfg.Toph.Token)
	req.Header.Set("Printd-ID", printdID)
	req.Header.Set("User-Agent", userAgent())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// userAgent returns the User-Agent Printd sends to Toph, such as "printd/0.12.0 (windows; amd64)". Builds without a release version send "dev".
func userAgent() string {
	v := version
	if v == "" {
		v = "dev"
	}
	return fmt.Sprintf("printd/%s (%s; %s)", v, runtime.GOOS, runtime.GOARCH)
}
