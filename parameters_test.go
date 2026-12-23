package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFetchParameters(t *testing.T) {
	for _, tc := range []struct {
		name          string
		status        int
		body          string
		want          Parameters
		wantErr       error // Error the result wraps, if any.
		wantRetryable bool
	}{
		{
			name:   "ok",
			status: http.StatusOK,
			body:   `{"ContestTitle":"Test Contest","ContestLocked":true}`,
			want:   Parameters{ContestTitle: "Test Contest", ContestLocked: true},
		},
		{
			name:   "not found",
			status: http.StatusNotFound,
			want:   Parameters{},
		},
		{
			name:    "forbidden",
			status:  http.StatusForbidden,
			wantErr: errInvalidToken,
		},
		{
			name:          "server error",
			status:        http.StatusInternalServerError,
			wantRetryable: true,
		},
		{
			name:          "invalid JSON",
			status:        http.StatusOK,
			body:          `{"ContestTitle":`,
			wantRetryable: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/api/printd/contests/6502f105025832238e865526/parameters", r.URL.Path)
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			cfg := Config{}
			cfg.initDefaults()
			cfg.Toph.BaseURL = srv.URL
			cfg.Toph.Token = "keyboardcat"
			cfg.Toph.ContestID = "6502f105025832238e865526"

			params, err := fetchParameters(context.Background(), cfg)
			switch {
			case tc.wantErr != nil:
				assert.ErrorIs(t, err, tc.wantErr)
				assert.False(t, errors.As(err, &retryableError{}))
			case tc.wantRetryable:
				assert.True(t, errors.As(err, &retryableError{}))
			default:
				assert.NoError(t, err)
				assert.Equal(t, tc.want, params)
			}
		})
	}
}
