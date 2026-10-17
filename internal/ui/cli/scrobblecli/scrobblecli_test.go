// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobblecli

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// terminal is a fake terminal: it answers each question in turn, records the questions, and
// runs a hook before an answer when one is set for that question.
type terminal struct {
	// hooks run before the answer to a question, by question.
	hooks map[string]func()
	// answers holds the answers, in order.
	answers []string
	// asked holds the questions, in order.
	asked []string
}

// The credentials of the fake services, distinctive so the tests can look for them.
const (
	// lbToken is the ListenBrainz token.
	lbToken = "lb-token-SECRET-1234"
	// enterPrompt is the question Last.fm's login waits on.
	enterPrompt = "Press Enter once gofi is allowed: "
)

// fmAccount is the Last.fm API account and user.
var fmAccount = lastfmtest.Account{
	Key: "fm-key-SECRET-5678", Secret: "fm-secret-SECRET-9abc", User: "nick-fm", Session: "fm-session-SECRET-def0",
}

// errTerminalClosed is what the terminal answers once it runs out of answers.
var errTerminalClosed = errors.New("no answer")

// asker returns the terminal's asker.
//
// Returns:
//   - secrets.Asker: the asker.
func (term *terminal) asker() secrets.Asker {
	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			term.asked = append(term.asked, label)

			if hook, ok := term.hooks[label]; ok {
				hook()
			}

			if len(term.answers) == 0 {
				return secrets.Secret{}, errTerminalClosed
			}

			answer := term.answers[0]
			term.answers = term.answers[1:]

			return secrets.New(answer), nil
		}
	}
}

// world is what a scrobble command reaches: a session, a memory secrets store, options that
// reach both fakes through a fake terminal, and the fakes.
type world struct {
	// sess is the session.
	sess *session.Session
	// creds is the secrets store.
	creds *secretstest.Memory
	// opts reaches the store, the terminal and the fakes.
	opts *Options
	// fm is the fake Last.fm.
	fm *lastfmtest.Fake
}

// fixture opens a session in a fresh data directory and returns its world, which asks term.
//
// Parameters:
//   - t: the test.
//   - term: the terminal.
//
// Returns:
//   - *world: the world.
func fixture(t *testing.T, term *terminal) *world {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	creds := secretstest.NewMemory()
	lb := listenbrainztest.New(t, lbToken, "nick")
	fm := lastfmtest.New(t, fmAccount)

	return &world{
		sess: sess, creds: creds, fm: fm,
		opts: &Options{
			Secrets:   func(context.Context) (secrets.Store, error) { return creds, nil },
			Ask:       term.asker(),
			HTTP:      httpx.NewClient(),
			Endpoints: scrobble.Endpoints{ListenBrainz: lb.URL(), Lastfm: fm.URL()},
		},
	}
}

// TestLoginListenBrainz covers linking ListenBrainz: the token is asked for, checked and
// stored, the status names the account, and nothing printed holds the token.
func TestLoginListenBrainz(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.NoError(t, LoginListenBrainz(ctx, &out, sess, opts))
	assert.Equal(t, "Linked ListenBrainz as nick.\n", out.String())
	assert.Equal(t, []string{"ListenBrainz user token: "}, term.asked)
	assert.Equal(t, lbToken, creds.Items()["scrobble/listenbrainz/token"].Reveal())

	out.Reset()
	require.NoError(t, Status(ctx, &out, sess))
	assert.Equal(t, "listenbrainz  linked as nick             on  0 queued\n"+
		"lastfm        not linked                 on  0 queued\n"+
		"servers       each server's own sign-in  on  0 queued\n", out.String())
	assert.NotContains(t, out.String(), lbToken)
}

// TestLoginListenBrainzRefused covers a token ListenBrainz refuses, an empty answer, a closed
// terminal and a secrets store that is down, none of which links anything. The store is opened
// before anything is asked.
func TestLoginListenBrainzRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{"wrong", ""}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.ErrorIs(t, LoginListenBrainz(ctx, &out, sess, opts), listenbrainz.ErrBadToken)
	require.ErrorIs(t, LoginListenBrainz(ctx, &out, sess, opts), ErrNoAnswer)
	require.ErrorIs(t, LoginListenBrainz(ctx, &out, sess, opts), errTerminalClosed)

	opts.Secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, LoginListenBrainz(ctx, &out, sess, opts), secrets.ErrUnavailable)
	assert.Len(t, term.asked, 3, "nothing is asked once the store is down")

	opts.Endpoints.ListenBrainz = "ftp://listenbrainz"
	opts.Secrets = func(context.Context) (secrets.Store, error) { return creds, nil }
	term.answers = []string{lbToken}
	require.ErrorIs(t, LoginListenBrainz(ctx, &out, sess, opts), listenbrainz.ErrBadURL)

	assert.Empty(t, creds.Items())
	assert.Empty(t, out.String())
}

// TestLoginLastfm covers linking Last.fm: the API key and the shared secret are asked for, the
// authorization page is printed, the login waits for the user to allow gofi, then the session
// key is stored. Neither the secret nor the session key is printed.
func TestLoginLastfm(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, fmAccount.Secret, ""}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts, fm := w.sess, w.creds, w.opts, w.fm
	term.hooks = map[string]func(){enterPrompt: fm.Allow}

	var out bytes.Buffer
	require.NoError(t, LoginLastfm(t.Context(), &out, sess, opts))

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

// TestLoginLastfmRefused covers the ways a Last.fm login fails: a wrong secret, which Last.fm
// refuses at once, a user who never allows gofi, a closed terminal at the wait, and a missing
// answer. None of them stores anything.
func TestLoginLastfmRefused(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{fmAccount.Key, "wrong"}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), lastfm.ErrSignIn)

	term.answers = []string{fmAccount.Key, fmAccount.Secret, ""}
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), lastfm.ErrNotAllowed)

	term.answers = []string{fmAccount.Key, fmAccount.Secret}
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), errTerminalClosed)

	term.answers = []string{fmAccount.Key, ""}
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), ErrNoAnswer)

	term.answers = []string{""}
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), ErrNoAnswer)

	term.answers = []string{fmAccount.Key, fmAccount.Secret}
	opts.Endpoints.Lastfm = "ftp://last.fm"
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), lastfm.ErrBadURL)

	opts.Secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, LoginLastfm(ctx, &out, sess, opts), secrets.ErrUnavailable)

	assert.Empty(t, creds.Items())
}

// TestLogout covers logging out: the credentials and the waiting plays go, the status says
// not linked, and a service gofi does not know is refused before the store opens.
func TestLogout(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, creds, opts := w.sess, w.creds, w.opts
	ctx := t.Context()

	var out bytes.Buffer
	require.NoError(t, LoginListenBrainz(ctx, &out, sess, opts))
	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO scrobble_queue (service, played_at, next_try) VALUES ('listenbrainz', 1, 1)`)

		return err
	}))

	out.Reset()
	require.NoError(t, Logout(ctx, &out, sess, scrobble.ListenBrainz, opts))
	assert.Equal(t, "Logged out of listenbrainz.\n", out.String())
	assert.Empty(t, creds.Items())

	statuses, err := scrobble.Statuses(ctx, sess.Store)
	require.NoError(t, err)
	assert.Equal(t, scrobble.Status{Service: scrobble.ListenBrainz, User: "", Queued: 0, Linked: false}, statuses[0])

	opts.Secrets = func(context.Context) (secrets.Store, error) { return nil, secrets.ErrUnavailable }
	require.ErrorIs(t, Logout(ctx, &out, sess, "spotify", opts), scrobble.ErrUnknownService)
	require.ErrorIs(t, Logout(ctx, &out, sess, scrobble.Lastfm, opts), secrets.ErrUnavailable)
}

// TestStatusSettings covers the status of services turned off, and of plays waiting for the
// servers.
func TestStatusSettings(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: nil, asked: nil}
	sess := fixture(t, term).sess
	ctx := t.Context()

	_, err := sess.Settings.Set(ctx, "scrobble.lastfm", []string{"false"})
	require.NoError(t, err)
	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx,
			`INSERT INTO scrobble_queue (service, played_at, next_try) VALUES ('navidrome:3', 1, 1)`)

		return execErr
	}))

	var out bytes.Buffer
	require.NoError(t, Status(ctx, &out, sess))
	assert.Equal(t, "listenbrainz  not linked                 on   0 queued\n"+
		"lastfm        not linked                 off  0 queued\n"+
		"servers       each server's own sign-in  on   1 queued\n", out.String())
}

// failingWriter fails every write.
type failingWriter struct{}

// errWrite is what failingWriter returns.
var errWrite = errors.New("disk full")

// Write fails.
//
// Returns:
//   - int: 0.
//   - error: errWrite.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// TestWriteFailures covers output that cannot be written, and a status whose database is
// closed.
func TestWriteFailures(t *testing.T) {
	t.Parallel()

	term := &terminal{hooks: nil, answers: []string{lbToken}, asked: nil}
	w := fixture(t, term)
	sess, opts := w.sess, w.opts
	ctx := t.Context()

	require.ErrorIs(t, LoginListenBrainz(ctx, failingWriter{}, sess, opts), errWrite)
	require.ErrorIs(t, Status(ctx, failingWriter{}, sess), errWrite)
	require.ErrorIs(t, Logout(ctx, failingWriter{}, sess, scrobble.ListenBrainz, opts), errWrite)

	require.NoError(t, sess.Store.Close())

	var out bytes.Buffer
	require.Error(t, Status(ctx, &out, sess))
}
