// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// podcastKeeper adds, refreshes and removes podcasts: the running gofi, or the database of a
// session the command holds.
type podcastKeeper interface {
	// AddPodcast subscribes to the podcast whose feed is at rawURL.
	AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error)
	// AddPrivatePodcast subscribes to the private podcast whose feed is at rawURL.
	AddPrivatePodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error)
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

// A session keeps the podcasts.
var _ podcastKeeper = sessionPodcasts{lib: nil}

// Add subscribes to a podcast. While gofi runs, the running gofi fetches a public feed and adds
// it. Otherwise the command does, under the instance lock. A private feed, whose URL carries
// credentials or which the user marks private, is added only by the command, with its URL kept
// in the secrets store: its URL is asked for when feed's is -, a private URL given on the command
// line is refused, and so is a private feed while gofi runs, since its URL never crosses gofi's
// socket.
//
// Parameters:
//   - ctx: bounds asking, connecting, the fetch and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - feed: the feed's URL, or - to ask for it, and whether it is private.
//   - opts: asks for the URL and opens the secrets store.
//
// Returns:
//   - error: [ErrPrivateArg], [ErrPrivateWhileRunning], a podcasts error such as
//     [podcasts.ErrExists] or [podcasts.ErrNoSecrets], or the connect, fetch or write failure.
func Add(ctx context.Context, out io.Writer, dataDir string, feed Feed, opts *Options) error {
	rawURL, private, err := feedURL(ctx, feed, opts.Ask)
	if err != nil {
		return err
	}

	return withKeeper(ctx, dataDir, opts, func(ctx context.Context, keeper podcastKeeper) error {
		add := keeper.AddPodcast
		if private {
			add = keeper.AddPrivatePodcast
		}

		podcast, addErr := add(ctx, rawURL)
		if addErr != nil {
			return addErr
		}

		return write(out, "Added %s, %s.\n", podcast.Title, episodeCount(podcast.Episodes))
	})
}

// Refresh fetches the feed of a podcast, or of every podcast when name is "", and reports what
// each refresh found. While gofi runs, the running gofi fetches them. Otherwise the command does,
// opening the secrets store for the private feeds.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the results are reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address, or "" for every podcast.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: [ErrSomeFailed] after reporting the refreshes that failed, a podcasts error such as
//     [podcasts.ErrNoPodcast], or the connect failure.
func Refresh(ctx context.Context, out io.Writer, dataDir, name string, opts *Options) error {
	return withKeeper(ctx, dataDir, opts, func(ctx context.Context, keeper podcastKeeper) error {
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

// Remove unsubscribes from a podcast, with its episodes, and a private podcast's URL leaves the
// secrets store. While gofi runs, the running gofi removes it.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrNoPodcast], or the connect or write failure.
func Remove(ctx context.Context, out io.Writer, dataDir, name string, opts *Options) error {
	return withKeeper(ctx, dataDir, opts, func(ctx context.Context, keeper podcastKeeper) error {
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

// AddPrivatePodcast subscribes the session to a private podcast, keeping its URL in the secrets
// store.
//
// Parameters:
//   - ctx: bounds opening the store, the fetch and the write.
//   - rawURL: the feed's full address.
//
// Returns:
//   - podcasts.Podcast: the podcast added.
//   - error: a podcasts error such as [podcasts.ErrNoSecrets], or the fetch or write failure.
func (s sessionPodcasts) AddPrivatePodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error) {
	return s.lib.AddPrivate(ctx, rawURL) //nolint:wrapcheck // podcasts errors already say what failed.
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
// or a session's of the command's own otherwise, whose library keeps the private feeds' URLs in
// the secrets store, and has moved there those the database still holds, as [useSession] does.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - opts: opens the secrets store for a session of the command's own.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withKeeper(
	ctx context.Context, dataDir string, opts *Options, fn func(ctx context.Context, keeper podcastKeeper) error,
) error {
	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, runningPodcasts{client: client}) },
		func(ctx context.Context, sess *session.Session) error {
			lib := podcasts.NewLibrary(sess.Store, httpx.NewClient())
			useSession(ctx, sess, opts, lib)

			return fn(ctx, sessionPodcasts{lib: lib})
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
