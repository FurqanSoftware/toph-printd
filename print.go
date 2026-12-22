package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type Print struct {
	ID         string
	Header     string
	Content    string
	Status     string
	PageLimit  int
	CreatedAt  time.Time
	ModifiedAt time.Time
}

func getNextPrint(ctx context.Context, cfg Config) (pr Print, err error) {
	b := bytes.Buffer{}

	q := url.Values{}
	if len(cfg.Scope.Rooms) > 0 {
		for _, room := range cfg.Scope.Rooms {
			q.Add("rooms", room)
		}
	} else if cfg.Scope.RoomPrefix != "" {
		q.Set("roomprefix", cfg.Scope.RoomPrefix)
	}

	path := "/api/printd/contests/" + cfg.Toph.ContestID + "/next_print"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}

	req, err := newTophRequest(ctx, cfg, "GET", path, nil)
	if err != nil {
		return Print{}, err
	}
	resp, err := doTophRequest(req)
	if err != nil {
		return Print{}, retryableError{tophError{"Could not reach Toph", err}}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		// Continue below.
	case http.StatusNotFound:
		return Print{}, noNextPrintError{
			contestLocked: resp.Header.Get("Toph-Contest-Locked") == "1",
		}
	case http.StatusForbidden:
		return Print{}, tophError{"Could not retrieve print", errInvalidToken}
	default:
		return Print{}, retryableError{tophError{fmt.Sprintf("Unexpected response from Toph: %s", resp.Status), nil}}
	}

	b.Reset()
	_, err = io.Copy(&b, resp.Body)
	if err != nil {
		return Print{}, retryableError{tophError{"Could not retrieve print", err}}
	}

	err = json.NewDecoder(&b).Decode(&pr)
	if err != nil {
		return Print{}, retryableError{tophError{"Could not parse response", err}}
	}
	if pr.ID == "" || pr.ID != filepath.Base(pr.ID) {
		return Print{}, tophError{"Invalid print ID in response", nil}
	}
	return pr, nil
}

func runPrintJob(ctx context.Context, cfg Config, pr Print) (PDF, error) {
	var name string
	if cfg.Printd.KeepPDF {
		name = pr.ID + ".pdf"
	} else {
		f, err := os.CreateTemp("", "printd-*.pdf")
		if err != nil {
			return PDF{}, pdfBuildError{err}
		}
		name = f.Name()
		f.Close()
		defer os.Remove(name)
	}

	start := time.Now()
	pdf, err := PDFBuilder{
		cfg: cfg,
	}.Build(name, pr)
	if err != nil {
		return PDF{}, pdfBuildError{err}
	}
	pdf.BuildTime = time.Since(start)

	if !cfg.Debug.DontPrint && pdf.PageCount > 0 {
		start = time.Now()
		err = printPDF(cfg, name)
		if err != nil {
			return PDF{}, err
		}
		pdf.DispatchTime = time.Since(start)
	}

	return pdf, nil
}

type Done struct {
	PageCount   int `json:"pageCount"`
	PageSkipped int `json:"pageSkipped"`
	BuildMs     int `json:"buildMs,omitempty"`    // Sent with telemetry on.
	DispatchMs  int `json:"dispatchMs,omitempty"` // Sent with telemetry on.
}

func markPrintDone(ctx context.Context, cfg Config, pr Print, pdf PDF) error {
	done := Done{
		PageCount:   pdf.PageCount,
		PageSkipped: pdf.PageSkipped,
	}
	if cfg.Printd.Telemetry {
		done.BuildMs = int(pdf.BuildTime.Milliseconds())
		done.DispatchMs = int(pdf.DispatchTime.Milliseconds())
	}
	body, err := json.Marshal(done)
	if err != nil {
		return err
	}
	req, err := newTophRequest(ctx, cfg, "POST", "/api/printd/prints/"+pr.ID+"/mark_done", bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := doTophRequest(req)
	if err != nil {
		return retryableError{tophError{"Could not reach Toph", err}}
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusForbidden:
		return tophError{"Could not mark print as done", errInvalidToken}
	case resp.StatusCode == http.StatusConflict:
		return printNotClaimedError{}
	default:
		return retryableError{tophError{fmt.Sprintf("Unexpected response from Toph: %s", resp.Status), nil}}
	}
}

// markPrintFailed tells Toph that pr could not be printed, with error code. It returns the print's new status on Toph: "Queued" when Toph will try it again, "Failed", or "" when Toph accepted the report but its answer couldn't be read.
func markPrintFailed(ctx context.Context, cfg Config, pr Print, code string) (string, error) {
	body, err := json.Marshal(struct {
		Code string `json:"code"`
	}{code})
	if err != nil {
		return "", err
	}
	req, err := newTophRequest(ctx, cfg, "POST", "/api/printd/prints/"+pr.ID+"/mark_failed", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	resp, err := doTophRequest(req)
	if err != nil {
		return "", retryableError{tophError{"Could not reach Toph", err}}
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		var res struct {
			Status string `json:"status"`
		}
		// Toph has recorded the failure, so an unreadable answer isn't retried.
		_ = json.NewDecoder(resp.Body).Decode(&res)
		return res.Status, nil
	case resp.StatusCode == http.StatusForbidden:
		return "", tophError{"Could not mark print as failed", errInvalidToken}
	case resp.StatusCode == http.StatusConflict:
		return "", printNotClaimedError{}
	default:
		return "", retryableError{tophError{fmt.Sprintf("Unexpected response from Toph: %s", resp.Status), nil}}
	}
}
