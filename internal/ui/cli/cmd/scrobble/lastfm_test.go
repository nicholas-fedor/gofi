// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLoginLastfm covers linking Last.fm. The API key and the shared secret are asked for, and
// the authorization page is printed. The login waits for the user to allow gofi, then the session
// key is stored. Neither the secret nor the session key is printed.
func TestLoginLastfm(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, fmAccount.Secret, ""}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts, fm := w.sess, w.creds, w.opts, w.fm
	term.hooks = map[string]func(){enterPrompt: fm.Allow}

	var out bytes.Buffer
	require.NoError(t, loginLastfm(t.Context(), &out, sess, opts))

	assert.Equal(t, []string{"Last.fm API key: ", "Last.fm shared secret: ", enterPrompt}, term.asked)
	assert.Equal(t, "Open this page and allow gofi to scrobble:\n"+
		"  https://www.last.fm/api/auth/?api_key="+fmAccount.Key+"&token=token-1\n"+
		"Linked Last.fm as nick-fm.\n", out.String())
	assert.NotContains(t, out.String(), fmAccount.Secret)
	assert.NotContains(t, out.String(), fmAccount.Session)

	items := creds.Items()
	assert.Equal(t, fmAccount.Key, items["scrobble/lastfm/api-key"].Reveal())
	assert.Equal(t, fmAccount.Secret, items["scrobble/lastfm/secret"].Reveal())
	assert.Equal(t, fmAccount.Session, items["scrobble/lastfm/session"].Reveal())
}

// TestLoginLastfmRefused covers the ways a Last.fm login fails:
//   - a wrong secret, which Last.fm refuses at once.
//   - a user who never allows gofi.
//   - a closed terminal at the wait.
//   - a missing answer.
//
// None of them stores anything.
func TestLoginLastfmRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, "wrong"}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), lastfm.ErrSignIn)

	term.answers = []string{fmAccount.Key, fmAccount.Secret, ""}
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), lastfm.ErrNotAllowed)

	term.answers = []string{fmAccount.Key, fmAccount.Secret}
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), errTerminalClosed)

	term.answers = []string{fmAccount.Key, ""}
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), errNoAnswer)

	term.answers = []string{""}
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), errNoAnswer)

	term.answers = []string{fmAccount.Key, fmAccount.Secret}
	opts.endpoints.Lastfm = "ftp://last.fm"
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), lastfm.ErrBadURL)

	opts.secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, loginLastfm(ctx, &out, sess, opts), secrets.ErrUnavailable)

	assert.Empty(t, creds.Items())
}
