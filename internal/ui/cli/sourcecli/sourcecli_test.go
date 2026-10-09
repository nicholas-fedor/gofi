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
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/resume"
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
// secrets store, then listing, testing and removing it, which drops its songs from the saved
// queue and keeps the rest.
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
	assert.Equal(t, "home works (navidrome).\n", out.String())

	acct, err := accounts.Find(ctx, sess.Store, "home")
	require.NoError(t, err)

	local := playback.Item{Source: "local", Ref: "/music/a.flac", Title: "a"}
	queued := playback.Saved{
		Items:   []playback.Item{{Source: remote.Key(&acct), Ref: "s1", Title: "b"}, local},
		Order:   []int{0, 1},
		Current: 1,
		Volume:  1,
	}
	require.NoError(t, resume.Save(ctx, sess.Store, &queued))

	out.Reset()
	require.NoError(t, Remove(ctx, &out, sess, "home", opts))
	assert.Equal(t, "Removed home.\n", out.String())
	assert.Empty(t, store.Items())

	loaded, err := resume.Load(ctx, sess.Store)
	require.NoError(t, err)
	assert.Equal(t, []playback.Item{local}, loaded.Items, "only the removed server's songs leave the queue")
	assert.Equal(t, 0, loaded.Current)

	out.Reset()
	require.NoError(t, List(ctx, &out, sess))
	assert.Contains(t, out.String(), "No sources yet")
}

// TestListNotInSearch covers the source list marking the sources a search of every source
// leaves out, after the user and whether or not there is one, and leaving the others as they
// are.
func TestListNotInSearch(t *testing.T) {
	t.Parallel()

	sess, store, _ := fixture(t)
	ctx := t.Context()

	for _, acct := range []accounts.Account{
		{Kind: KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true},
		{Kind: KindSubsonic, Name: "attic", URL: "https://attic.example", User: "nick", InSearch: false},
		{Kind: remote.KindPlex, Name: "plex", URL: "https://plex.example", User: "", InSearch: false},
	} {
		_, err := accounts.Add(ctx, sess.Store, store, &acct, map[string]secrets.Secret{"apikey": secrets.New("k")})
		require.NoError(t, err)
	}

	var out bytes.Buffer
	require.NoError(t, List(ctx, &out, sess))
	assert.Equal(t, "attic  subsonic  https://attic.example  nick  not in search\n"+
		"home   subsonic  https://music.example  nick\n"+
		"plex   plex      https://plex.example     not in search\n", out.String())
}

// TestAddReservedName covers every add command refusing the name of the local music folders,
// in any case, before it asks for anything or opens the secrets store, which is down here.
// Nothing is added.
func TestAddReservedName(t *testing.T) {
	t.Parallel()

	// tests lists each add command, run with the given name.
	tests := []struct {
		// add runs the command.
		add func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *Options) error
		// name names the case.
		name string
		// source is the name the source is added under.
		source string
	}{
		{
			name: "subsonic", source: "local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *Options) error {
				t.Helper()

				return AddSubsonic(t.Context(), out, sess, name, "https://music.example",
					SubsonicLogin{User: "nick", APIKey: false}, opts)
			},
		},
		{
			name: "jellyfin", source: "Local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *Options) error {
				t.Helper()

				return AddJellyfin(t.Context(), out, sess, name, "https://jellyfin.example", "nick", opts)
			},
		},
		{
			name: "plex", source: "LOCAL",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *Options) error {
				t.Helper()

				return AddPlex(t.Context(), out, sess, name, PlexLogin{TV: "http://127.0.0.1:1"}, opts)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sess, store, opts := fixture(t)
			store.SetDown(true)

			var out bytes.Buffer
			require.ErrorIs(t, tt.add(t, &out, sess, tt.source, opts), accounts.ErrReservedName)
			assert.Empty(t, out.String())

			all, err := accounts.List(t.Context(), sess.Store)
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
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
