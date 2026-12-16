// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sortkeys"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// progressPrinter prints how far a scan has come, at most once a second.
//
// It prints nothing in the first second. A quick scan prints only its summary.
type progressPrinter struct {
	// next is the earliest time the next line prints.
	next time.Time
	// out is where the lines go.
	out io.Writer
}

// progressEvery is the least time between two lines of a scan's progress.
const progressEvery = time.Second

// sessionIndexer returns the indexer of a session, for a scan without a running gofi. The
// indexer indexes the folders the session's settings hold, or the OS music folder when they
// hold none. When ffmpeg is installed, it reads the formats only ffmpeg decodes.
//
// Parameters:
//   - ctx: bounds looking for ffmpeg.
//   - sess: the session, which holds the instance lock.
//
// Returns:
//   - *scan.Indexer: the indexer.
func sessionIndexer(ctx context.Context, sess *session.Session) *scan.Indexer {
	// ffmpeg only reads lengths for the scan, so it keeps each file's own rate.
	ff, err := ffmpeg.Find(ctx, 0)
	if err != nil {
		ff = nil
	}

	articles := sortkeys.New(sess.Settings, nil)

	//nolint:errcheck // A failed read keeps the default articles, and the running gofi keys the names again.
	_ = articles.Load(ctx)

	return scan.NewIndexer(&scan.IndexerOptions{
		DB: sess.Store, Settings: sess.Settings, FFmpeg: ff, Log: nil, Progress: nil, Scanned: nil,
		Articles: articles.Current,
	})
}

// scanLibrary indexes the configured folders, or the OS music folder when none are set. It
// prints how far the scan has come to errOut about once a second, from a second in. At the end
// it prints a summary to out. While gofi runs, the running gofi scans as the one writer of its
// database. It lists what the scan found at once. Otherwise the command scans under the
// instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and the scan.
//   - out: where the summary goes.
//   - errOut: where the progress goes.
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - error: the refusal of a scan with no music folder, or the connect, open, settings, scan or
//     print failure, naming the command.
func scanLibrary(ctx context.Context, out, errOut io.Writer, dataDir string) error {
	start := time.Now()
	progress := newProgressPrinter(errOut, start)

	err := session.Through(ctx, dataDir,
		func(client *ipc.Client) scan.LibraryScanner { return scan.Remote{Client: client} },
		func(ctx context.Context, sess *session.Session) scan.LibraryScanner { return sessionIndexer(ctx, sess) },
		func(ctx context.Context, scanner scan.LibraryScanner) error {
			return scanWith(ctx, out, scanner, progress, start)
		},
	)
	if err != nil {
		return fmt.Errorf("local scan: %w", err)
	}

	return nil
}

// scanWith indexes the music folders through scanner and prints the summary.
//
// Parameters:
//   - ctx: bounds the scan.
//   - out: where the summary goes.
//   - scanner: scans.
//   - progress: prints how far the scan has come.
//   - start: when the command started, which the summary counts the time from.
//
// Returns:
//   - error: the scan or print failure.
func scanWith(
	ctx context.Context, out io.Writer, scanner scan.LibraryScanner, progress *progressPrinter, start time.Time,
) error {
	res, err := scanner.ScanLibrary(ctx, progress.report)
	if err != nil {
		return err //nolint:wrapcheck // The running gofi's and the scan's errors say what failed.
	}

	return printResult(out, &res, time.Since(start))
}

// printResult writes the scan summary, missing folders and the first errors.
//
// Parameters:
//   - out: where the summary goes.
//   - res: what the scan found.
//   - elapsed: how long the command took.
//
// Returns:
//   - error: the write failure.
func printResult(out io.Writer, res *source.ScanResult, elapsed time.Duration) error {
	total := res.Added + res.Updated + res.Unchanged

	lines := []string{fmt.Sprintf(
		"%d tracks in %s: %d added, %d updated, %d removed, %d failed",
		total, elapsed.Round(time.Millisecond), res.Added, res.Updated, res.Removed, res.Failed,
	)}

	for _, root := range res.Missing {
		lines = append(lines, "not found, tracks kept: "+root)
	}

	for _, err := range res.Errors {
		lines = append(lines, "error: "+err.Error())
	}

	if res.Failed > len(res.Errors) {
		lines = append(lines, fmt.Sprintf("and %d more errors", res.Failed-len(res.Errors)))
	}

	return output.Line(out, "%s\n", strings.Join(lines, "\n"))
}

// newProgressPrinter returns the printer of a scan that started at start.
//
// Parameters:
//   - out: where the lines go.
//   - start: when the scan started.
//
// Returns:
//   - *progressPrinter: the printer, which prints its first line a second after start.
func newProgressPrinter(out io.Writer, start time.Time) *progressPrinter {
	return &progressPrinter{next: start.Add(progressEvery), out: out}
}

// report prints how far the scan has come, unless a line printed within the last second.
//
// The line is a courtesy, so a failed write is ignored and the scan goes on.
//
// Parameters:
//   - found: how many audio files the scan has come to.
//   - total: how many audio files the scan's count found, which files added since can pass.
func (p *progressPrinter) report(found, total int) {
	now := time.Now()
	if now.Before(p.next) {
		return
	}

	p.next = now.Add(progressEvery)

	_, _ = fmt.Fprintf(p.out, "Scanning %d of %d files\n", found, max(found, total))
}
