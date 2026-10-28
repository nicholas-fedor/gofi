// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// podcastKeeper adds, refreshes and removes podcasts: the running gofi, or the database of a
// session the command holds.
type podcastKeeper interface {
	// AddPodcast subscribes to the podcast whose feed is at rawURL.
	AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error)
	// AddPrivatePodcast subscribes to the private podcast whose feed is at rawURL.
	AddPrivatePodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error)
	// ImportPodcasts adds the feeds of a subscription list, leaving out the ones added already.
	ImportPodcasts(ctx context.Context, feeds []feed.Outline) (podcasts.Tally, error)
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

// runningPodcasts keeps the podcasts of the running gofi, through its socket, which a private
// feed's address never crosses.
type runningPodcasts struct {
	// client is the connection to the running gofi.
	client *ipc.Client
}

// errPrivateWhileRunning is returned for a private feed while gofi runs, since its URL never
// crosses gofi's socket.
var errPrivateWhileRunning = errors.New("already running: quit it first to add a private feed")

var (
	// A session keeps the podcasts.
	_ podcastKeeper = sessionPodcasts{lib: nil}
	// The running gofi keeps the podcasts, but never a private feed's address.
	_ podcastKeeper = runningPodcasts{client: nil}
)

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
func (s sessionPodcasts) ImportPodcasts(ctx context.Context, feeds []feed.Outline) (podcasts.Tally, error) {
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

// AddPodcast subscribes the running gofi to a public podcast, and refuses a private feed.
//
// Parameters:
//   - ctx: bounds the call.
//   - rawURL: the feed's address.
//
// Returns:
//   - podcasts.Podcast: the podcast added.
//   - error: [errPrivateWhileRunning], or the call failure.
func (r runningPodcasts) AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error) {
	if podcasts.Private(rawURL) {
		return podcasts.Podcast{}, errPrivateWhileRunning
	}

	return r.client.AddPodcast(ctx, rawURL) //nolint:wrapcheck // The running gofi's errors say what failed.
}

// AddPrivatePodcast refuses, since a private feed's address never crosses gofi's socket.
//
// Parameters:
//   - _: the context, which a refusal does not need.
//   - _: the feed's address, which is not sent.
//
// Returns:
//   - podcasts.Podcast: the zero podcast.
//   - error: [errPrivateWhileRunning].
func (runningPodcasts) AddPrivatePodcast(_ context.Context, _ string) (podcasts.Podcast, error) {
	return podcasts.Podcast{}, errPrivateWhileRunning
}

// ImportPodcasts adds the feeds of a subscription list to the running gofi, and refuses a list
// with a private feed before sending any of it.
//
// Parameters:
//   - ctx: bounds the call.
//   - feeds: the list's feeds.
//
// Returns:
//   - podcasts.Tally: how many were added and left out, and the failures.
//   - error: [errPrivateWhileRunning], or the call failure.
func (r runningPodcasts) ImportPodcasts(ctx context.Context, feeds []feed.Outline) (podcasts.Tally, error) {
	if slices.ContainsFunc(feeds, func(listed feed.Outline) bool { return podcasts.Private(listed.URL) }) {
		return podcasts.Tally{}, errPrivateWhileRunning
	}

	return r.client.ImportPodcasts(ctx, feeds) //nolint:wrapcheck // The running gofi's errors say what failed.
}

// RefreshPodcasts has the running gofi fetch its feeds.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast, or "" for every podcast.
//
// Returns:
//   - []podcasts.Refreshed: what each refresh did.
//   - error: the call failure.
func (r runningPodcasts) RefreshPodcasts(ctx context.Context, name string) ([]podcasts.Refreshed, error) {
	return r.client.RefreshPodcasts(ctx, name) //nolint:wrapcheck // The running gofi's errors say what failed.
}

// RemovePodcast unsubscribes the running gofi from a podcast, which forgets a private feed's
// address itself.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the podcast.
//
// Returns:
//   - podcasts.Podcast: the podcast removed.
//   - error: the call failure.
func (r runningPodcasts) RemovePodcast(ctx context.Context, name string) (podcasts.Podcast, error) {
	return r.client.RemovePodcast(ctx, name) //nolint:wrapcheck // The running gofi's errors say what failed.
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
	ctx context.Context, dataDir string, opts *options, fn func(ctx context.Context, keeper podcastKeeper) error,
) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, runningPodcasts{client: client}) },
		func(ctx context.Context, sess *session.Session) error {
			lib := podcasts.NewLibrary(sess.Store, httpx.NewClient())
			useSession(ctx, sess, opts, lib)

			return fn(ctx, sessionPodcasts{lib: lib})
		},
	)
}

// useSession readies the podcasts of a session the command holds: the library opens the secrets
// store once, when a private feed needs it, and moves the private feed addresses the database
// still holds into the store. A move that fails is reported to the warnings with the count of
// podcasts it leaves, and the command goes on.
//
// Parameters:
//   - ctx: bounds the move.
//   - sess: the session.
//   - opts: opens the secrets store, and receives the warnings.
//   - lib: the library of the session's database.
func useSession(ctx context.Context, sess *session.Session, opts *options, lib *podcasts.Library) {
	open := sync.OnceValues(func() (secrets.Store, error) { return opts.openSecrets(ctx, sess) })

	lib.UseSecrets(func(context.Context) (secrets.Store, error) { return open() })

	sealed, err := lib.Seal(ctx)
	if err == nil || opts.warn == nil {
		return
	}

	if sealed.Left > 0 {
		//nolint:errcheck // A warning that cannot be written has nowhere else to go.
		_ = output.Line(opts.warn, "%d private podcast feeds stay in the database: %v\n", sealed.Left, err)

		return
	}

	//nolint:errcheck // A warning that cannot be written has nowhere else to go.
	_ = output.Line(opts.warn,
		"The private podcast feeds moved to the secrets store, but the database was not rewritten: %v\n", err)
}
