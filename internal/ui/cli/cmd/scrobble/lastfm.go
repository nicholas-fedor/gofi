// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// loginLastfm links Last.fm with the user's own API account. It asks for the API key and the
// shared secret, then prints the page where the user allows gofi. It waits for the user, then
// fetches the session key. Nothing is stored unless Last.fm hands out the session.
//
// Parameters:
//   - ctx: bounds the questions, the calls and the writes.
//   - out: where the page and the result go.
//   - sess: the session, whose database records the link.
//   - opts: the secrets store, the prompt, the HTTP client and the API root.
//
// Returns:
//   - error: a refusal of an empty answer, a refusal matching [lastfm.ErrSignIn] or
//     [lastfm.ErrNotAllowed], or the failure.
func loginLastfm(ctx context.Context, out io.Writer, sess *session.Session, opts *options) error {
	store, err := opts.secrets(ctx)
	if err != nil {
		return err
	}

	key, err := askCredential(ctx, opts.ask, "Last.fm API key: ")
	if err != nil {
		return err
	}

	secret, err := askCredential(ctx, opts.ask, "Last.fm shared secret: ")
	if err != nil {
		return err
	}

	client, err := lastfm.New(opts.endpoints.Lastfm, key, secret, opts.http)
	if err != nil {
		return fmt.Errorf("last.fm: %w", err)
	}

	token, err := client.Token(ctx)
	if err != nil {
		return fmt.Errorf("log in to Last.fm: %w", err)
	}

	// The page carries the API key, so only this prompt reveals it. No log ever does.
	err = output.Line(out, "Open this page and allow gofi to scrobble:\n  %s\n", client.AuthorizeURL(token).Reveal())
	if err != nil {
		return err
	}

	_, err = opts.ask("Press Enter once gofi is allowed: ")(ctx)
	if err != nil {
		return fmt.Errorf("wait for Last.fm: %w", err)
	}

	signedIn, err := client.Session(ctx, token)
	if err != nil {
		return fmt.Errorf("log in to Last.fm: %w", err)
	}

	err = scrobble.LinkLastfm(ctx, sess.Store, store, key, secret, signedIn.Key, signedIn.User)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return output.Line(out, "Linked Last.fm as %s.\n", signedIn.User)
}
