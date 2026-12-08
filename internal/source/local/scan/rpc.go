// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// LibraryScanner indexes the music folders, as gofi local scan asks: the [Indexer] of the
// running gofi or of a command that runs without it, or [Remote] through the running gofi.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders. As it goes, it hands progress how many audio files
	// it has come to and how many there are, on the goroutine that called it.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error)
}

// Remote indexes the music folders of the running gofi over its socket. Its failure is the
// running gofi's or the connection's. The running gofi's failure is an [*ipc.Error], which is
// [ipc.CodeInvalidParams] for the caller's mistake.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// scanProgress is how far a scan of the music folders has come.
type scanProgress struct {
	// Found is how many audio files the scan has come to, changed or not.
	Found int `json:"found"`
	// Total is how many audio files the music folders held when the scan started.
	Total int `json:"total"`
}

// scanResult is what a scan found, as it is sent over the socket.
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

// progressEvery is the least time between two notes of a scan's progress. It limits the notes on
// the socket to four a second while the scan comes to thousands of files a second.
const progressEvery = 250 * time.Millisecond

// scanMethod indexes the music folders, sending its progress before its result.
var scanMethod = ipc.StreamMethod[ipc.None, scanProgress, scanResult]{
	Name: "local.scan", Note: "local.progress",
}

// The indexer and the running gofi both scan the music folders.
var (
	_ LibraryScanner = (*Indexer)(nil)
	_ LibraryScanner = Remote{Client: nil}
)

// Serve registers the scan method of the running gofi, which indexes its music folders through
// scanner. The method sends how far the scan has come at most once every 250 ms before the
// result. A client that hangs up stops the scan at the next note, as canceling gofi local scan
// stops it without the running gofi.
//
// Parameters:
//   - srv: the server.
//   - scanner: the running gofi's indexer.
func Serve(srv *ipc.Server, scanner LibraryScanner) {
	ipc.RegisterStream(srv, scanMethod,
		func(ctx context.Context, _ ipc.None, notify func(note scanProgress) error) (scanResult, error) {
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()

			var last time.Time

			report := func(found, total int) {
				now := time.Now()
				if now.Sub(last) < progressEvery {
					return
				}

				last = now

				err := notify(scanProgress{Found: found, Total: total})
				if err != nil {
					cancel()
				}
			}

			res, err := scanner.ScanLibrary(ctx, report)
			if err != nil {
				return scanResult{}, ipc.Fail("scan library", err)
			}

			return resultOf(&res), nil
		})
}

// ScanLibrary indexes the music folders of the running gofi, as gofi local scan does without
// it. While it waits, it hands progress how far the scan has come, a few times a second.
//
// Parameters:
//   - ctx: bounds the call. Canceling it closes the connection, which stops the scan.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - source.ScanResult: what the scan found, with each failure's message.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for no music folders to scan.
func (r Remote) ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error) {
	res, err := ipc.CallStream(ctx, r.Client, scanMethod, ipc.None{}, func(at scanProgress) error {
		progress(at.Found, at.Total)

		return nil
	})
	if err != nil {
		return source.ScanResult{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return res.result(), nil
}

// result turns what a scan found back into a [source.ScanResult].
//
// Returns:
//   - source.ScanResult: the result, with each failure as an error made from its message.
func (r *scanResult) result() source.ScanResult {
	errs := make([]error, 0, len(r.Errors))
	for _, message := range r.Errors {
		errs = append(errs, errors.New(message)) //nolint:err113 // The failure crossed the socket as its message.
	}

	return source.ScanResult{
		Errors: errs, Missing: r.Missing, Added: r.Added, Updated: r.Updated, Removed: r.Removed,
		Unchanged: r.Unchanged, Failed: r.Failed,
	}
}

// resultOf converts what a scan found to its wire form.
//
// Parameters:
//   - res: what the scan found.
//
// Returns:
//   - scanResult: the wire form, with each failure as its message.
func resultOf(res *source.ScanResult) scanResult {
	messages := make([]string, 0, len(res.Errors))
	for _, err := range res.Errors {
		messages = append(messages, err.Error())
	}

	return scanResult{
		Errors: messages, Missing: res.Missing, Added: res.Added, Updated: res.Updated, Removed: res.Removed,
		Unchanged: res.Unchanged, Failed: res.Failed,
	}
}
