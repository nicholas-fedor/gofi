// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
)

// jellyfinToken is the token the fake Jellyfin hands out.
const jellyfinToken = "jf-token-123"

// fakeJellyfin answers logins with the test password and describes itself to the token.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func fakeJellyfin(t *testing.T, approve bool) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/QuickConnect/Enabled":
			_, _ = w.Write([]byte("true"))

			return
		case "/QuickConnect/Initiate":
			_, _ = w.Write([]byte(`{"Secret":"qc-1","Code":"482193"}`))

			return
		case "/QuickConnect/Connect":
			_, _ = w.Write([]byte(`{"Authenticated":` + strconv.FormatBool(approve) + `}`))

			return
		case "/Users/AuthenticateWithQuickConnect":
			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Name":"nick"},"AccessToken":"` + jellyfinToken + `"}`))

			return
		default:
			// The password login and the calls that need the token follow.
		}

		if r.URL.Path == "/Users/AuthenticateByName" {
			var body map[string]string

			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["Pw"] != password {
				w.WriteHeader(http.StatusUnauthorized)

				return
			}

			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Name":"nick"},"AccessToken":"` + jellyfinToken + `"}`))

			return
		}

		if !strings.Contains(r.Header.Get("Authorization"), jellyfinToken) {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		if r.URL.Path != "/System/Info" {
			w.WriteHeader(http.StatusNotFound)

			return
		}

		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.11.0"}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestJellyfinLifecycle covers adding a Jellyfin server, then testing it. The add stores only the
// token and keeps the user and device IDs as details.
func TestJellyfinLifecycle(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t, true)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts))
	assert.Equal(t, "Added den (Jellyfin 10.11.0).\n", out.String())

	items := store.Items()
	require.Len(t, items, 1)

	for _, value := range items {
		assert.Equal(t, jellyfinToken, value.Reveal(), "only the token is stored")
	}

	acct, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, "u1", acct.Extra[jellyfin.ExtraUser])
	assert.True(t, strings.HasPrefix(acct.Extra[jellyfin.ExtraDevice], "gofi-"))

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den works (jellyfin).\n", out.String())
}

// TestAddJellyfinRefusals covers no user, a wrong password, a bad URL and an unavailable
// secrets store, none of which add anything.
func TestAddJellyfinRefusals(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t, true)
	sess, store, opts := fixture(t, "wrong")
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "den", server.URL, sourceflags.AddFlags{}, opts), errNoJellyfinUser)
	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts), jellyfin.ErrBadCredentials)
	require.Error(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts), "no answers left")

	_, _, opts = fixture(t, password)
	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "den", "jf.example", nickLogin(), opts), jellyfin.ErrBadURL)

	store.SetDown(true)

	_, downStore, downOpts := fixture(t, password)
	downStore.SetDown(true)
	require.Error(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), downOpts))

	_, err := accounts.Find(ctx, sess.Store, "den")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// nickLogin returns the flags of a password login as nick.
//
// Returns:
//   - sourceflags.AddFlags: the flags.
func nickLogin() sourceflags.AddFlags {
	return sourceflags.AddFlags{User: "nick"}
}

// TestAddJellyfinQuickConnect covers adding a server through Quick Connect. The code to approve
// is shown, and no password is asked. Only the token is stored. A code nobody approves in time
// adds nothing.
func TestAddJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	sess, store, opts := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	opts.Wait = 5 * time.Second
	login := sourceflags.AddFlags{QuickConnect: true}
	require.NoError(t, addJellyfin(ctx, &out, sess, "den", fakeJellyfin(t, true).URL, login, opts))
	assert.Contains(t, out.String(), "482193")
	assert.Contains(t, out.String(), "Added den (Jellyfin 10.11.0).")

	items := store.Items()
	require.Len(t, items, 1)

	for _, value := range items {
		assert.Equal(t, jellyfinToken, value.Reveal())
	}

	opts.Wait = 20 * time.Millisecond
	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "slow", fakeJellyfin(t, false).URL, login, opts), errNotApproved)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// fastPlex readies opts to sign in against the fake, polling fast. It returns the flags that
// choose server.
//
// Parameters:
//   - opts: the options, whose Plex kind and wait change.
//   - fake: the fake Plex.
//   - server: the server to choose, or "".
//
// Returns:
//   - sourceflags.AddFlags: the flags.
func fastPlex(opts *options, fake *plextest.Fake, server string) sourceflags.AddFlags {
	withKind(opts, accounts.KindPlex, plex.Kind{TV: fake.URL(), Poll: time.Millisecond})
	opts.Wait = 5 * time.Second

	return sourceflags.AddFlags{Server: server}
}

// TestPlexLifecycle covers a Plex server from its sign-in to its tests:
//   - signing in through a PIN approved after two polls.
//   - adding the only server, with its tokens kept in the secrets store, then testing it.
//   - a test after the server gave gofi a new token. plex.tv renews it for the test alone, and
//     the secrets store does not keep it.
//   - a test once plex.tv refuses the sign-in, which names the commands that link the server
//     again.
func TestPlexLifecycle(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 2, [2]int{3, 2})
	sess, store, opts := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addPlex(ctx, &out, sess, "den", fastPlex(opts, fake, ""), opts))
	assert.Contains(t, out.String(), "https://app.plex.tv/auth#?")
	assert.Contains(t, out.String(), "Added den (Plex server Den at "+fake.URL()+").")

	acct, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, plextest.Machine, acct.Extra[plex.ExtraMachine])
	assert.ElementsMatch(t, []string{plex.FieldToken, plex.FieldAccount}, acct.Fields)

	token, err := store.Get(ctx, secrets.Item(acct.ID, plex.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den works (plex).\n", out.String())

	stored := fake.ServerToken()
	lookups := fake.Lookups()

	fake.Expire()
	require.NotEqual(t, stored, fake.ServerToken())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts), "the test renews the refused token")
	assert.Equal(t, "den works (plex).\n", out.String())
	assert.Greater(t, fake.Lookups(), lookups, "the renewal asked plex.tv")

	kept, err := store.Get(ctx, secrets.Item(acct.ID, plex.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, stored, kept.Reveal(), "the test keeps no renewed token")

	fake.Revoke()

	err = testAccount(ctx, &out, sess, "den", opts)
	require.ErrorIs(t, err, plexkind.ErrSignedOut)
	assert.Contains(t, err.Error(),
		"signed out of plex.tv (run gofi source remove den, then gofi source add plex den)")
}

// TestAddPlexRefusals covers an unknown server name, a sign-in nobody approves, and an
// unavailable secrets store.
func TestAddPlexRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var out bytes.Buffer

	fake := plextest.New(t, 0, [2]int{1, 0})
	sess, store, opts := fixture(t)
	require.ErrorIs(t, addPlex(ctx, &out, sess, "den", fastPlex(opts, fake, "Attic"), opts), plex.ErrNoServer)
	require.NoError(t, addPlex(ctx, &out, sess, "named", fastPlex(opts, fake, "den"), opts), "names match in any case")

	slow := plextest.New(t, 1000, [2]int{1, 0})
	login := fastPlex(opts, slow, "")
	opts.Wait = 20 * time.Millisecond
	require.ErrorIs(t, addPlex(ctx, &out, sess, "slow", login, opts), errNotApproved)

	store.SetDown(true)
	require.ErrorIs(t, addPlex(ctx, &out, sess, "down", fastPlex(opts, fake, ""), opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAdditions covers each kind's addition against the kind it signs in with:
//   - every method its flags pick is one the kind declares.
//   - every secret field of those methods has a question.
//   - every field its arguments fill is one a method takes.
func TestAdditions(t *testing.T) {
	t.Parallel()

	connector := manager.NewConnector(testKinds())
	flags := []sourceflags.AddFlags{
		{User: "nick"}, {APIKey: true}, {QuickConnect: true}, {Cookies: "firefox"}, {Google: true}, {},
	}

	for i := range additions {
		add := &additions[i]

		t.Run(add.kind, func(t *testing.T) {
			t.Parallel()

			kind, err := connector.Kind(add.kind)
			require.NoError(t, err)

			taken := map[string]bool{}

			for j := range flags {
				method, pickErr := add.method(&flags[j])
				if pickErr != nil {
					continue
				}

				declared, declErr := signin.MethodNamed(kind.Methods(), method)
				require.NoError(t, declErr)

				for _, field := range declared.Fields {
					taken[field.Name] = true

					if field.Secret {
						assert.Contains(t, add.questions, field.Name, "%s asks for %s", method, field.Name)
					}
				}
			}

			for _, field := range add.args {
				assert.True(t, taken[field], "a method takes %s", field)
			}
		})
	}
}
