// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package librarycli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// searchLimit is how many results search prints.
const searchLimit = 50

// ErrNoFolders is returned when no music folder is configured and the OS reports none.
var ErrNoFolders = errors.New("no music folders, set library.paths with gofi config set")

// Scan indexes the configured folders and prints a summary.
func Scan(ctx context.Context, out io.Writer, sess *session.Session) error {
	roots, err := folders(ctx, sess)
	if err != nil {
		return err
	}

	start := time.Now()

	scanner := library.NewScanner(sess.Store)

	// ffmpeg only reads lengths for the scan, so its output rate does not matter here.
	ff, err := audio.FindFFmpeg(audio.DefaultSampleRate)
	if err == nil {
		scanner.UseFFmpeg(ff)
	}

	res, err := scanner.Scan(ctx, roots)
	if err != nil {
		return fmt.Errorf("scan library: %w", err)
	}

	return printResult(out, &res, time.Since(start))
}

// folders returns library.paths, or the OS music folder when none are set.
func folders(ctx context.Context, sess *session.Session) ([]string, error) {
	roots, err := sess.Settings.Paths(ctx, "library.paths")
	if err != nil {
		return nil, fmt.Errorf("read library folders: %w", err)
	}

	if len(roots) > 0 {
		return roots, nil
	}

	music := dirs.Music()
	if music == "" {
		return nil, ErrNoFolders
	}

	_, err = os.Stat(music)
	if err != nil {
		return nil, ErrNoFolders
	}

	return []string{music}, nil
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
