// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLoginListenBrainz covers linking ListenBrainz. The token is asked for, checked and stored.
// The status names the account, and nothing printed holds the token.
func TestLoginListenBrainz(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.NoError(t, loginListenBrainz(ctx, &out, sess, opts))
	assert.Equal(t, "Linked ListenBrainz as nick.\n", out.String())
	assert.Equal(t, []string{"ListenBrainz user token: "}, term.asked)
	assert.Equal(t, lbToken, creds.Items()["scrobble/listenbrainz/token"].Reveal())

	out.Reset()
	require.NoError(t, showStatus(ctx, &out, sess, scrobble.Builtin(scrobble.DefaultEndpoints())))
	assert.Equal(t, "listenbrainz  linked as nick             on  0 queued\n"+
		"lastfm        not linked                 on  0 queued\n"+
		"servers       each server's own sign-in  on  0 queued\n", out.String())
	assert.NotContains(t, out.String(), lbToken)
}

// TestLoginListenBrainzRefused covers a token ListenBrainz refuses, an empty answer, a closed
// terminal and a secrets store that is down. None of them links anything. The store is opened
// before anything is asked.
func TestLoginListenBrainzRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{"wrong", ""}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.ErrorIs(t, loginListenBrainz(ctx, &out, sess, opts), listenbrainz.ErrBadToken)
	require.ErrorIs(t, loginListenBrainz(ctx, &out, sess, opts), errNoAnswer)
	require.ErrorIs(t, loginListenBrainz(ctx, &out, sess, opts), errTerminalClosed)

	opts.secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, loginListenBrainz(ctx, &out, sess, opts), secrets.ErrUnavailable)
	assert.Len(t, term.asked, 3, "nothing is asked once the store is down")

	opts.endpoints.ListenBrainz = "ftp://listenbrainz"
	opts.secrets = func(context.Context) (secrets.Store, error) { return creds, nil }
	term.answers = []string{lbToken}
	require.ErrorIs(t, loginListenBrainz(ctx, &out, sess, opts), listenbrainz.ErrBadURL)

	assert.Empty(t, creds.Items())
	assert.Empty(t, out.String())
}
