// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// service returns the world's service with a name.
//
// Parameters:
//   - t: the test.
//   - opts: the world's options.
//   - name: the service's name.
//
// Returns:
//   - scrobble.Service: the service.
func service(t *testing.T, opts *options, name string) scrobble.Service {
	t.Helper()

	found, err := opts.services.Named(name)
	require.NoError(t, err)

	return found
}

// TestLoginListenBrainz covers linking ListenBrainz. The token is asked for, checked, and stored
// but never printed, and the status shows the account.
func TestLoginListenBrainz(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.NoError(t, login(ctx, &out, sess, service(t, opts, scrobble.ListenBrainz), opts))
	assert.Equal(t, "Linked ListenBrainz as nick.\n", out.String())
	assert.Equal(t, []string{"ListenBrainz user token: "}, term.asked)
	assert.Equal(t, lbToken, creds.Items()["scrobble/listenbrainz/token"].Reveal())

	out.Reset()
	require.NoError(t, showStatus(ctx, &out, sess, servicesAt(listenbrainz.DefaultURL, lastfm.DefaultURL)))
	assert.Equal(t, "listenbrainz  linked as nick             on  0 queued\n"+
		"lastfm        not linked                 on  0 queued\n"+
		"servers       each server's own sign-in  on  0 queued\n", out.String())
	assert.NotContains(t, out.String(), lbToken)
}

// TestLoginListenBrainzRefused covers a token ListenBrainz refuses, an empty answer, a closed
// terminal, and a secrets store that is down, each of which leaves ListenBrainz unlinked. The store
// is opened before anything is asked.
func TestLoginListenBrainzRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{"wrong", ""}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()
	lb := service(t, opts, scrobble.ListenBrainz)

	var out bytes.Buffer
	require.ErrorIs(t, login(ctx, &out, sess, lb, opts), listenbrainz.ErrBadToken)
	require.ErrorIs(t, login(ctx, &out, sess, lb, opts), errNoAnswer)
	require.ErrorIs(t, login(ctx, &out, sess, lb, opts), errTerminalClosed)

	opts.secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, login(ctx, &out, sess, lb, opts), secrets.ErrUnavailable)
	assert.Len(t, term.asked, 3, "nothing is asked once the store is down")

	opts.secrets = func(context.Context) (secrets.Store, error) { return creds, nil }
	term.answers = []string{lbToken}
	require.EqualError(t, login(ctx, &out, sess, service(t, &options{
		secrets: nil, ask: nil, http: nil,
		services: servicesAt("ftp://listenbrainz", lastfm.DefaultURL),
	}, scrobble.ListenBrainz), opts), "listenbrainz: ListenBrainz address must start with http:// or https://")

	assert.Empty(t, creds.Items())
	assert.Empty(t, out.String())
}

// TestLoginLastfm covers linking Last.fm. It asks for the API key and the shared secret, prints the
// authorization page, and stores the session key once the user allows gofi. The secret and the
// session key are never printed.
func TestLoginLastfm(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, fmAccount.Secret}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts, fm := w.sess, w.creds, w.opts, w.fm

	fm.AllowAll()

	var out bytes.Buffer
	require.NoError(t, login(t.Context(), &out, sess, service(t, opts, scrobble.Lastfm), opts))

	assert.Equal(t, []string{"Last.fm API key: ", "Last.fm shared secret: "}, term.asked)
	assert.Equal(t, "Open this page and allow gofi to scrobble:\n"+
		"  https://www.last.fm/api/auth/?api_key="+fmAccount.Key+"&token="+lastfmtest.TokenPrefix+"1\n"+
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
//   - a user who does not allow gofi before the wait ends.
//   - a missing answer.
//
// Each leaves the secrets store empty.
func TestLoginLastfmRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, "wrong"}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()
	fm := service(t, opts, scrobble.Lastfm)

	var out bytes.Buffer
	require.ErrorIs(t, login(ctx, &out, sess, fm, opts), lastfm.ErrSignIn)

	waiting, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	term.answers = []string{fmAccount.Key, fmAccount.Secret}
	require.ErrorIs(t, login(waiting, &out, sess, fm, opts), context.DeadlineExceeded)

	term.answers = []string{fmAccount.Key, ""}
	require.ErrorIs(t, login(ctx, &out, sess, fm, opts), errNoAnswer)

	term.answers = []string{""}
	require.ErrorIs(t, login(ctx, &out, sess, fm, opts), errNoAnswer)

	assert.Empty(t, creds.Items())
}
