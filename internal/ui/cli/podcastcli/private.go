// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Options holds what the podcast commands reach the outside world through.
type Options struct {
	// Secrets opens the credential store the user chose, for a session the command holds,
	// usually as [OpenSecrets] does.
	Secrets func(ctx context.Context, sess *session.Session) (secrets.Store, error)
	// Ask asks for a private feed's URL, without echo on a terminal.
	Ask secrets.Asker
	// Warn receives what a command says besides its result, such as private feeds whose
	// addresses stay in the database.
	Warn io.Writer
}

// Feed names the feed podcast add subscribes to.
type Feed struct {
	// URL is the feed's address, or - to ask for it.
	URL string
	// Private keeps the address in the secrets store, for a feed whose token is in its path.
	Private bool
}

// runningPodcasts keeps the podcasts of the running gofi, through its socket, which a private
// feed's address never crosses.
type runningPodcasts struct {
	// client is the connection to the running gofi.
	client *ipc.Client
}

// Private feeds.
const (
	// askURL is the URL argument that asks for the URL instead.
	askURL = "-"
	// urlLabel asks for a private feed's URL.
	urlLabel = "Feed URL: "
)

var (
	// ErrPrivateArg is returned for a private feed's URL given on the command line, where shell
	// history and other users' process lists see it. The error does not repeat it.
	ErrPrivateArg = errors.New("private feed: add it with gofi podcast add -, which asks for its URL")
	// ErrPrivateWhileRunning is returned for a private feed while gofi runs, since its URL
	// never crosses gofi's socket.
	ErrPrivateWhileRunning = errors.New("already running: quit it first to add a private feed")
)

// The running gofi keeps the podcasts, but never a private feed's address.
var _ podcastKeeper = runningPodcasts{client: nil}

// OpenSecrets returns how a podcast command opens the store the session's settings name, once,
// asking for the secrets file's passphrase through ask when the file keeps the credentials.
//
// Parameters:
//   - ask: asks for the passphrase.
//
// Returns:
//   - func(context.Context, *session.Session) (secrets.Store, error): opens the store.
func OpenSecrets(ask secrets.Asker) func(ctx context.Context, sess *session.Session) (secrets.Store, error) {
	return func(ctx context.Context, sess *session.Session) (secrets.Store, error) {
		return sess.Secrets(ctx, ask)
	}
}

// AddPodcast subscribes the running gofi to a public podcast, and refuses a private feed.
//
// Parameters:
//   - ctx: bounds the call.
//   - rawURL: the feed's address.
//
// Returns:
//   - podcasts.Podcast: the podcast added.
//   - error: [ErrPrivateWhileRunning], or the call failure.
func (r runningPodcasts) AddPodcast(ctx context.Context, rawURL string) (podcasts.Podcast, error) {
	if podcasts.Private(rawURL) {
		return podcasts.Podcast{}, ErrPrivateWhileRunning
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
//   - error: [ErrPrivateWhileRunning].
func (runningPodcasts) AddPrivatePodcast(_ context.Context, _ string) (podcasts.Podcast, error) {
	return podcasts.Podcast{}, ErrPrivateWhileRunning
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
//   - error: [ErrPrivateWhileRunning], or the call failure.
func (r runningPodcasts) ImportPodcasts(ctx context.Context, feeds []podcasts.Outline) (podcasts.Tally, error) {
	if slices.ContainsFunc(feeds, func(feed podcasts.Outline) bool { return podcasts.Private(feed.URL) }) {
		return podcasts.Tally{}, ErrPrivateWhileRunning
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

// feedURL returns the feed podcast add subscribes to, asking for its URL for -, and whether it
// is private. A private feed's URL given on the command line is refused without repeating it.
//
// Parameters:
//   - ctx: bounds the question.
//   - feed: the feed the command names.
//   - ask: asks for the URL.
//
// Returns:
//   - string: the feed's URL.
//   - bool: whether the feed is private.
//   - error: [ErrPrivateArg], or the failure to ask.
func feedURL(ctx context.Context, feed Feed, ask secrets.Asker) (string, bool, error) {
	if feed.URL != askURL {
		if feed.Private || podcasts.Private(feed.URL) {
			return "", false, ErrPrivateArg
		}

		return feed.URL, false, nil
	}

	answer, err := ask(urlLabel)(ctx)
	if err != nil {
		return "", false, fmt.Errorf("ask for the feed URL: %w", err)
	}

	rawURL := strings.TrimSpace(answer.Reveal())

	return rawURL, feed.Private || podcasts.Private(rawURL), nil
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
func useSession(ctx context.Context, sess *session.Session, opts *Options, lib *podcasts.Library) {
	open := sync.OnceValues(func() (secrets.Store, error) { return opts.Secrets(ctx, sess) })

	lib.UseSecrets(func(context.Context) (secrets.Store, error) { return open() })

	sealed, err := lib.Seal(ctx)
	if err == nil || opts.Warn == nil {
		return
	}

	if sealed.Left > 0 {
		_, _ = fmt.Fprintf(opts.Warn,
			"%d private podcast feeds stay in the database: %v\n", sealed.Left, err)

		return
	}

	_, _ = fmt.Fprintf(opts.Warn,
		"The private podcast feeds moved to the secrets store, but the database was not rewritten: %v\n", err)
}
