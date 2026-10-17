// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// feedArg names the feed podcast add subscribes to.
type feedArg struct {
	// url is the feed's address, or - to ask for it.
	url string
	// private keeps the address in the secrets store, for a feed whose token is in its path.
	private bool
}

// Asking for a private feed's URL.
const (
	// askURL is the URL argument that asks for the URL instead.
	askURL = "-"
	// urlLabel asks for a private feed's URL.
	urlLabel = "Feed URL: "
)

// ErrPrivateArg is returned for a private feed's URL given on the command line, where shell
// history and other users' process lists see it. The error does not repeat it.
var ErrPrivateArg = errors.New("private feed: add it with gofi podcast add -, which asks for its URL")

// addPodcast subscribes to a podcast. While gofi runs, the running gofi fetches a public feed
// and adds it. Otherwise the command does, under the instance lock. A private feed, whose URL
// carries credentials or which the user marks private, is added only by the command, with its
// URL kept in the secrets store: its URL is asked for when feed's is -, a private URL given on
// the command line is refused, and so is a private feed while gofi runs, since its URL never
// crosses gofi's socket.
//
// Parameters:
//   - ctx: bounds asking, connecting, the fetch and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - feed: the feed's URL, or - to ask for it, and whether it is private.
//   - opts: asks for the URL and opens the secrets store.
//
// Returns:
//   - error: [ErrPrivateArg], [errPrivateWhileRunning], a podcasts error such as
//     [podcasts.ErrExists] or [podcasts.ErrNoSecrets], or the connect, fetch or write failure.
func addPodcast(ctx context.Context, out io.Writer, dataDir string, feed feedArg, opts *options) error {
	rawURL, private, err := feedURL(ctx, feed, opts.ask)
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

		return output.Line(out, "Added %s, %s.\n", podcast.Title, episodeCount(podcast.Episodes))
	})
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
func feedURL(ctx context.Context, feed feedArg, ask secrets.Asker) (string, bool, error) {
	if feed.url != askURL {
		if feed.private || podcasts.Private(feed.url) {
			return "", false, ErrPrivateArg
		}

		return feed.url, false, nil
	}

	answer, err := ask(urlLabel)(ctx)
	if err != nil {
		return "", false, fmt.Errorf("ask for the feed URL: %w", err)
	}

	rawURL := strings.TrimSpace(answer.Reveal())

	return rawURL, feed.private || podcasts.Private(rawURL), nil
}
