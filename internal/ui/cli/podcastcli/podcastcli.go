// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// podcastKeeper adds, refreshes and removes podcasts: the running gofi, or the database of a
// session the command holds.
type podcastKeeper interface {
	// AddPodcast subscribes to the podcast whose feed is at rawURL.
	AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error)
	// ImportPodcasts adds the feeds of a subscription list, leaving out the ones added already.
	ImportPodcasts(ctx context.Context, feeds []podcasts.Outline) (podcasts.Tally, error)
	// RefreshPodcasts fetches the feed of the podcast name names, or of every podcast for "".
	RefreshPodcasts(ctx context.Context, name string) ([]podcasts.Refreshed, error)
	// RemovePodcast unsubscribes from the podcast name names.
	RemovePodcast(ctx context.Context, name string) (podcasts.Podcast, error)
}

// sessionPodcasts keeps the podcasts of a session, without a running gofi.
type sessionPodcasts struct {
	// lib fetches the feeds into the session's database.
	lib *podcasts.Library
}

// ErrSomeFailed is returned when some of the feeds a command fetched failed, after the command
// reported each.
var ErrSomeFailed = errors.New("some feeds failed")

// The running gofi and a session both keep the podcasts.
var (
	_ podcastKeeper = (*ipc.Client)(nil)
	_ podcastKeeper = sessionPodcasts{lib: nil}
)

// Add subscribes to a podcast. While gofi runs, the running gofi fetches the feed and adds it.
// Otherwise the command does, under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, the fetch and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - rawURL: the feed's address.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrExists], or the connect, fetch or write
//     failure.
func Add(ctx context.Context, out io.Writer, dataDir, rawURL string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper podcastKeeper) error {
		podcast, err := keeper.AddPodcast(ctx, rawURL)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the podcasts errors say what failed.
		}

		return write(out, "Added %s, %s.\n", podcast.Title, episodeCount(podcast.Episodes))
	})
}

// Refresh fetches the feed of a podcast, or of every podcast when name is "", and reports what
// each refresh found. While gofi runs, the running gofi fetches them.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the results are reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address, or "" for every podcast.
//
// Returns:
//   - error: [ErrSomeFailed] after reporting the refreshes that failed, a podcasts error such as
//     [podcasts.ErrNoPodcast], or the connect failure.
func Refresh(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper podcastKeeper) error {
		results, err := keeper.RefreshPodcasts(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the podcasts errors say what failed.
		}

		if len(results) == 0 {
			return write(out, "No podcasts yet. Add one with gofi podcast add.\n")
		}

		failed := 0

		for _, result := range results {
			err = write(out, "%s: %s\n", result.Podcast.Title, refreshText(&result))
			if err != nil {
				return err
			}

			if result.Err != nil {
				failed++
			}
		}

		if failed > 0 {
			return fmt.Errorf("%w: %d of %d", ErrSomeFailed, failed, len(results))
		}

		return nil
	})
}

// Remove unsubscribes from a podcast, with its episodes. While gofi runs, the running gofi
// removes it.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrNoPodcast], or the connect or write failure.
func Remove(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper podcastKeeper) error {
		podcast, err := keeper.RemovePodcast(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the podcasts errors say what failed.
		}

		return write(out, "Removed %s.\n", podcast.Title)
	})
}

// AddPodcast subscribes the session to a podcast.
//
// Parameters:
//   - ctx: bounds the fetch and the write.
//   - rawURL: the feed's address.
//
// Returns:
//   - podcasts.Podcast: the podcast added.
//   - error: a podcasts error, or the fetch or write failure.
func (s sessionPodcasts) AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error) {
	return s.lib.Add(ctx, rawURL) //nolint:wrapcheck // podcasts errors already say what failed.
}

// ImportPodcasts adds the feeds of a subscription list to the session.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - feeds: the list's feeds.
//
// Returns:
//   - podcasts.Tally: how many were added and left out, and the failures.
//   - error: always nil, as each failure is in the tally.
func (s sessionPodcasts) ImportPodcasts(ctx context.Context, feeds []podcasts.Outline) (podcasts.Tally, error) {
	return s.lib.Import(ctx, feeds), nil
}

// RefreshPodcasts fetches the session's feeds.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - []podcasts.Refreshed: what each refresh did.
//   - error: a podcasts error, or the lookup failure.
func (s sessionPodcasts) RefreshPodcasts(ctx context.Context, name string) ([]podcasts.Refreshed, error) {
	return s.lib.Refresh(ctx, name) //nolint:wrapcheck // podcasts errors already say what failed.
}

// RemovePodcast unsubscribes the session from a podcast.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the podcast.
//
// Returns:
//   - podcasts.Podcast: the podcast removed.
//   - error: a podcasts error, or the write failure.
func (s sessionPodcasts) RemovePodcast(ctx context.Context, name string) (podcasts.Podcast, error) {
	return s.lib.Remove(ctx, name) //nolint:wrapcheck // podcasts errors already say what failed.
}

// refreshText describes what refreshing one podcast found.
//
// Parameters:
//   - result: the refresh.
//
// Returns:
//   - string: the description, such as 2 new episodes or up to date.
func refreshText(result *podcasts.Refreshed) string {
	switch {
	case result.Err != nil:
		return "could not refresh: " + result.Err.Error()
	case result.New > 0:
		return newCount(result.New)
	default:
		return "up to date"
	}
}

// withKeeper runs fn with the podcasts of a data directory: the running gofi's while one runs,
// or a session's of the command's own otherwise.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withKeeper(ctx context.Context, dataDir string, fn func(ctx context.Context, keeper podcastKeeper) error) error {
	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error {
			return fn(ctx, sessionPodcasts{lib: podcasts.NewLibrary(sess.Store, httpx.NewClient())})
		},
	)
}

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
