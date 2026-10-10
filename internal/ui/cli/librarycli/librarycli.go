// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package librarycli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// libraryScanner indexes the music folders: the running gofi, or the database of a session the
// command holds.
type libraryScanner interface {
	// ScanLibrary indexes the music folders, handing progress how many audio files it has come
	// to and how many there are.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (library.Result, error)
}

// sessionScanner indexes the music folders of a session, without a running gofi.
type sessionScanner struct {
	// sess is the session, which holds the instance lock.
	sess *session.Session
}

// searchLimit is how many results search prints.
const searchLimit = 50

// The running gofi and a session both scan the music folders.
var (
	_ libraryScanner = (*ipc.Client)(nil)
	_ libraryScanner = sessionScanner{sess: nil}
)

// Scan indexes the configured folders, or the OS music folder when none are set. It prints how
// far the scan has come to errOut about once a second, from a second in, and a summary to out at
// the end. While gofi runs, the running gofi scans, as the one writer of its database, and lists
// what the scan found at once. Otherwise the command scans under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and the scan.
//   - out: where the summary goes.
//   - errOut: where the progress goes.
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - error: [library.ErrNoFolders], or the connect, open, settings, scan or print failure.
func Scan(ctx context.Context, out, errOut io.Writer, dataDir string) error {
	start := time.Now()
	progress := newProgressPrinter(errOut, start)

	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error {
			return scanWith(ctx, out, client, progress, start)
		},
		func(ctx context.Context, sess *session.Session) error {
			return scanWith(ctx, out, sessionScanner{sess: sess}, progress, start)
		},
	)
}

// ScanLibrary indexes the folders the session's settings hold, or the OS music folder when they
// hold none, reading the formats only ffmpeg decodes when it is installed.
//
// Parameters:
//   - ctx: bounds the count and the scan.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: [library.ErrNoFolders], or the settings or scan failure.
func (s sessionScanner) ScanLibrary(ctx context.Context, progress func(found, total int)) (library.Result, error) {
	folders, err := s.sess.Settings.Paths(ctx, "library.paths")
	if err != nil {
		return library.Result{}, fmt.Errorf("read library folders: %w", err)
	}

	roots, err := library.Roots(folders, dirs.Music())
	if err != nil {
		return library.Result{}, err //nolint:wrapcheck // The error says what to set.
	}

	scanner := library.NewScanner(s.sess.Store)

	// ffmpeg only reads lengths for the scan, so its output rate does not matter here.
	ff, err := audio.FindFFmpeg(audio.DefaultSampleRate)
	if err == nil {
		scanner.UseFFmpeg(ff)
	}

	res, err := scanner.ScanCounted(ctx, roots, progress)
	if err != nil {
		return library.Result{}, fmt.Errorf("scan library: %w", err)
	}

	return res, nil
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
	ctx context.Context, out io.Writer, scanner libraryScanner, progress *progressPrinter, start time.Time,
) error {
	res, err := scanner.ScanLibrary(ctx, progress.report)
	if err != nil {
		return err //nolint:wrapcheck // The running gofi's and the scan's errors say what failed.
	}

	return printResult(out, &res, time.Since(start))
}

// printResult writes the scan summary, missing folders and the first errors.
func printResult(out io.Writer, res *library.Result, elapsed time.Duration) error {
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

	for _, line := range lines {
		_, err := fmt.Fprintln(out, line)
		if err != nil {
			return fmt.Errorf("print scan result: %w", err)
		}
	}

	return nil
}

// Search prints the tracks matching query.
func Search(ctx context.Context, out io.Writer, sess *session.Session, query string) error {
	tracks, err := library.Search(ctx, sess.Store, query, searchLimit)
	if err != nil {
		return fmt.Errorf("search library: %w", err)
	}

	for i := range tracks {
		_, err = fmt.Fprintln(out, describe(&tracks[i]))
		if err != nil {
			return fmt.Errorf("print results: %w", err)
		}
	}

	return nil
}

// describe formats a track as "artist - title (album) m:ss".
func describe(track *library.Track) string {
	line := track.Title
	if track.Artist != "" {
		line = track.Artist + " - " + line
	}

	if track.Album != "" {
		line += " (" + track.Album + ")"
	}

	minutes := int(track.Duration / time.Minute)
	seconds := int(track.Duration % time.Minute / time.Second)

	return fmt.Sprintf("%s  %d:%02d", line, minutes, seconds)
}
