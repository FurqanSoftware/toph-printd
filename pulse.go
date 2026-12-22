package main

import (
	"context"
	"net/http"
	"time"

	"github.com/FurqanSoftware/pog"
)

func pulseLoop(ctx context.Context, cfg Config, exitch chan struct{}) {
L:
	for {
		var (
			resp *http.Response
			req  *http.Request
		)
		body, err := pulseBody(cfg)
		if err != nil {
			pog.Error(err)
			goto Retry
		}
		req, err = newTophRequest(ctx, cfg, "POST", "/api/printd/pulse?contest="+cfg.Toph.ContestID, body)
		if err != nil {
			pog.Error(err)
			goto Retry
		}
		resp, err = doTophRequest(req)
		if err != nil {
			pog.Errorln("Could not send pulse:", err)
			goto Retry
		}
		resp.Body.Close()

	Retry:
		select {
		case <-exitch:
			break L
		case <-time.After(5 * time.Second):
		}
	}
}
