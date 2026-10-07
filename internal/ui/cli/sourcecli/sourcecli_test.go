// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// The fake server's account.
const (
	// password is the account's password.
	password = "correct horse"
	// apiKey is a key the server accepts.
	apiKey = "key-123"
)

// errNoAnswer is what the test asker returns when it runs out of answers.
var errNoAnswer = errors.New("no answer")

// navidrome is a fake Navidrome that accepts the test password as a token, or the API key.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		sum := md5.Sum([]byte(password + query.Get("s")))

		w.Header().Set("Content-Type", "application/json")

		if query.Get("t") != hex.EncodeToString(sum[:]) && query.Get("apiKey") != apiKey {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.53.3","openSubsonic":true}}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// answers returns an asker that gives each answer in turn.
//
// Parameters:
//   - replies: the answers.
//
// Returns:
//   - secrets.Asker: the asker.
func answers(replies ...string) secrets.Asker {
	next := 0

	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			if next >= len(replies) {
				return secrets.Secret{}, errNoAnswer
			}

			next++

			return secrets.New(replies[next-1]), nil
		}
	}
}

// fixture opens a session and options backed by an in-memory secrets store.
//
// Parameters:
//   - t: the test.
//   - replies: the answers to questions.
//
// Returns:
//   - *session.Session: the session.
//   - *secretstest.Memory: the secrets store.
//   - *Options: the options.
func fixture(t *testing.T, replies ...string) (*session.Session, *secretstest.Memory, *Options) {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	store := secretstest.NewMemory()
	opts := &Options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask:  answers(replies...),
		HTTP: httpx.NewClient(),
	}

	return sess, store, opts
}

// TestSourceLifecycle covers adding a server with a password, which leaves only a token in the
// secrets store, then listing, testing and removing it.
func TestSourceLifecycle(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, AddSubsonic(ctx, &out, sess, "home", server.URL, SubsonicLogin{User: "nick", APIKey: false}, opts))
	assert.Equal(t, "Added home (navidrome 0.53.3).\n", out.String())

	for item, value := range store.Items() {
		assert.NotEqual(t, password, value.Reveal(), "the password is not stored, %s", item)
	}

	out.Reset()
	require.NoError(t, List(ctx, &out, sess))
	assert.Equal(t, "home  subsonic  "+server.URL+"  nick\n", out.String())

	out.Reset()
	require.NoError(t, Test(ctx, &out, sess, "home", opts))
	assert.Equal(t, "home works (navidrome 0.53.3).\n", out.String())

	out.Reset()
	require.NoError(t, Remove(ctx, &out, sess, "home", opts))
	assert.Equal(t, "Removed home.\n", out.String())
	assert.Empty(t, store.Items())

	out.Reset()
	require.NoError(t, List(ctx, &out, sess))
	assert.Contains(t, out.String(), "No sources yet")
}

// TestAddSubsonicAPIKey covers adding a server with an API key.
func TestAddSubsonicAPIKey(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, apiKey)

	var out bytes.Buffer
	require.NoError(t, AddSubsonic(t.Context(), &out, sess, "home", server.URL, SubsonicLogin{User: "", APIKey: true}, opts))
	assert.Len(t, store.Items(), 1)
}

// TestAddSubsonicRefusals covers the ways an add fails before anything is stored: no user, an
// unavailable store, no answer, a bad URL and a refused login.
func TestAddSubsonicRefusals(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	ctx := t.Context()
	user := SubsonicLogin{User: "nick", APIKey: false}

	var out bytes.Buffer

	sess, store, opts := fixture(t, "wrong", password)
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", server.URL, SubsonicLogin{}, opts), ErrNoUser)
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", server.URL, user, opts), subsonic.ErrBadCredentials)
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", "music.example", user, opts), subsonic.ErrBadURL)
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", server.URL, user, opts), errNoAnswer)

	keyless := SubsonicLogin{User: "", APIKey: true}
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", server.URL, keyless, opts), errNoAnswer)

	store.SetDown(true)
	require.ErrorIs(t, AddSubsonic(ctx, &out, sess, "home", server.URL, user, opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount, "nothing was added")
}

// TestUnknownSource covers test and remove naming a source that does not exist, and the secrets
// store being down for an existing one.
func TestUnknownSource(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, Test(ctx, &out, sess, "nope", opts), accounts.ErrNoAccount)
	require.ErrorIs(t, Remove(ctx, &out, sess, "nope", opts), accounts.ErrNoAccount)

	require.NoError(t, AddSubsonic(ctx, &out, sess, "home", server.URL, SubsonicLogin{User: "nick"}, opts))

	store.SetDown(true)
	require.ErrorIs(t, Test(ctx, &out, sess, "home", opts), secrets.ErrUnavailable)
	require.ErrorIs(t, Remove(ctx, &out, sess, "home", opts), secrets.ErrUnavailable)

	store.SetDown(false)
	server.Close()
	require.Error(t, Test(ctx, &out, sess, "home", opts))
}

// TestOpenSecrets covers opening the file store the settings name, which asks for the
// passphrase, and failing closed when the file is missing.
func TestOpenSecrets(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()

	_, err := sess.Settings.Set(ctx, "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	_, err = OpenSecrets(sess, answers("pw"))(ctx)
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), secrets.FileOptions{WorkFactor: 10}))

	store, err := OpenSecrets(sess, answers("pw"))(ctx)
	require.NoError(t, err)
	require.NoError(t, store.Check(ctx))

	_, err = OpenSecrets(sess, answers("nope"))(ctx)
	require.ErrorIs(t, err, secrets.ErrWrongPassphrase)
}

// TestDescribe covers naming servers that report more or less about themselves.
func TestDescribe(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "navidrome 0.53.3", describe(&subsonic.Server{Type: "navidrome", Version: "0.53.3"}))
	assert.Equal(t, "gonic", describe(&subsonic.Server{Type: "gonic"}))
	assert.Equal(t, "Subsonic API 1.16.1", describe(&subsonic.Server{API: "1.16.1"}))
	assert.True(t, strings.HasPrefix(describe(&subsonic.Server{}), "Subsonic API"))
}

// TestSync covers syncing every source, one by name, a name that does not exist, no sources at
// all, and a server that has gone away.
func TestSync(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, Sync(ctx, &out, sess, "", opts))
	assert.Contains(t, out.String(), "No sources yet")

	require.NoError(t, AddSubsonic(ctx, &out, sess, "home", server.URL, SubsonicLogin{User: "nick"}, opts))

	out.Reset()
	var progress bytes.Buffer

	opts.Progress = &progress

	require.NoError(t, Sync(ctx, &out, sess, "", opts))
	assert.Equal(t, "home: 0 songs (0 added, 0 updated, 0 removed)\n", out.String())
	assert.Equal(t, "\r\x1b[K", progress.String(), "the progress line is cleared")

	out.Reset()
	require.NoError(t, Sync(ctx, &out, sess, "home", opts))
	assert.Equal(t, "home: 0 songs (0 added, 0 updated, 0 removed)\n", out.String())

	require.ErrorIs(t, Sync(ctx, &out, sess, "nope", opts), accounts.ErrNoAccount)

	store.SetDown(true)
	require.ErrorIs(t, Sync(ctx, &out, sess, "home", opts), secrets.ErrUnavailable)

	store.SetDown(false)
	server.Close()
	require.Error(t, Sync(ctx, &out, sess, "home", opts))
}

// TestSummary covers the sync summary for a fetch and for an unchanged server, the progress
// line, and the count format.
func TestSummary(t *testing.T) {
	t.Parallel()

	fetched := remote.SyncReport{
		Result: library.SyncResult{Added: 1200, Updated: 3, Removed: 0, Total: 98765}, UpToDate: false,
	}
	assert.Equal(t, "home: 98,765 songs (1,200 added, 3 updated, 0 removed)", summary("home", &fetched))

	same := remote.SyncReport{Result: library.SyncResult{Total: 1000000}, UpToDate: true}
	assert.Equal(t, "home: up to date, 1,000,000 songs", summary("home", &same))

	var out bytes.Buffer

	progressLine(&out, "home")(12500)
	assert.Equal(t, "\rhome: fetched 12,500 songs", out.String())
	assert.Nil(t, progressLine(nil, "home"))

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000"} {
		assert.Equal(t, want, thousands(n))
	}
}
