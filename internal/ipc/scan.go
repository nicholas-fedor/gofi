// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library"
)

// LibraryScanner indexes the music folders of the instance.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders, handing progress how many audio files it has come
	// to and how many there are as it goes, on the goroutine that called it.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (library.Result, error)
}

// scanProgress is how far a scan of the music folders has come.
type scanProgress struct {
	// Found is how many audio files the scan has come to, changed or not.
	Found int `json:"found"`
	// Total is how many audio files the music folders held when the scan started.
	Total int `json:"total"`
}

// scanResult is what a scan found, as the protocol carries it.
type scanResult struct {
	// Errors are the messages of the first failures.
	Errors []string `json:"errors"`
	// Missing are the folders that could not be opened or held nothing, whose tracks were kept.
	Missing []string `json:"missing"`
	// Added is how many tracks were added.
	Added int `json:"added"`
	// Updated is how many tracks were read again.
	Updated int `json:"updated"`
	// Removed is how many tracks were removed.
	Removed int `json:"removed"`
	// Unchanged is how many tracks were left as they were.
	Unchanged int `json:"unchanged"`
	// Failed is how many files could not be read.
	Failed int `json:"failed"`
}

// progressNote is the notification that carries a scan's progress, ahead of its result.
type progressNote struct {
	// JSONRPC is always "2.0".
	JSONRPC string `json:"jsonrpc"`
	// Method is library.progress.
	Method string `json:"method"`
	// Params is how far the scan has come.
	Params scanProgress `json:"params"`
}

// progressEvery is the least time between two notifications of a scan's progress, which keeps
// the socket quiet while the scan comes to thousands of files a second.
const progressEvery = 250 * time.Millisecond

// ScanLibrary indexes the music folders of the instance, as gofi library scan does without one,
// handing progress how far the scan has come, a few times a second, while it waits.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection, which stops the scan.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - library.Result: what the scan found, with each failure's message.
//   - error: the call failure, a [CodeInvalidParams] error for no music folders to scan.
func (c *Client) ScanLibrary(ctx context.Context, progress func(found, total int)) (library.Result, error) {
	note := func(method string, params json.RawMessage) error {
		if method != methodLibraryProgress {
			return fmt.Errorf("read %s: %w", methodLibraryScan, errMismatch)
		}

		var at scanProgress

		err := json.Unmarshal(params, &at)
		if err != nil {
			return fmt.Errorf("decode scan progress: %w", err)
		}

		progress(at.Found, at.Total)

		return nil
	}

	var result scanResult

	err := c.callNoted(ctx, methodLibraryScan, nil, &result, note)
	if err != nil {
		return library.Result{}, err
	}

	return result.libraryResult(), nil
}

// scanLibrary indexes the music folders, sending how far the scan has come at most once each
// progressEvery before the result. A client that hangs up stops the scan at the next
// notification, as canceling gofi library scan stops it without an instance.
//
// Parameters:
//   - ctx: cancellation for the scan.
//   - _: the params, which the scan takes none of.
//   - notify: sends the progress notifications.
//
// Returns:
//   - any: the scanResult.
//   - error: the settings or scan failure.
func (s *Server) scanLibrary(ctx context.Context, _ json.RawMessage, notify notifier) (any, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var last time.Time

	report := func(found, total int) {
		now := time.Now()
		if now.Sub(last) < progressEvery {
			return
		}

		last = now

		at := scanProgress{Found: found, Total: total}

		err := notify(progressNote{Params: at, JSONRPC: jsonrpcVersion, Method: methodLibraryProgress})
		if err != nil {
			cancel()
		}
	}

	res, err := s.keeper.ScanLibrary(ctx, report)
	if err != nil {
		return nil, keepError("scan library", err)
	}

	return scanResultOf(&res), nil
}

// libraryResult turns what a scan found back into a [library.Result].
//
// Returns:
//   - library.Result: the result, with each failure an error carrying its message.
func (r *scanResult) libraryResult() library.Result {
	errs := make([]error, 0, len(r.Errors))
	for _, message := range r.Errors {
		errs = append(errs, errors.New(message)) //nolint:err113 // The failure crossed the socket as its message.
	}

	return library.Result{
		Errors: errs, Missing: r.Missing, Added: r.Added, Updated: r.Updated, Removed: r.Removed,
		Unchanged: r.Unchanged, Failed: r.Failed,
	}
}

// scanResultOf converts what a scan found to its wire form.
//
// Parameters:
//   - res: what the scan found.
//
// Returns:
//   - scanResult: the wire form, with each failure as its message.
func scanResultOf(res *library.Result) scanResult {
	messages := make([]string, 0, len(res.Errors))
	for _, err := range res.Errors {
		messages = append(messages, err.Error())
	}

	return scanResult{
		Errors: messages, Missing: res.Missing, Added: res.Added, Updated: res.Updated, Removed: res.Removed,
		Unchanged: res.Unchanged, Failed: res.Failed,
	}
}
