// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
)

// jellyfinToken is the token the fake Jellyfin hands out.
const jellyfinToken = "jf-token-123"

// fakeJellyfin answers logins with the test password and describes itself to the token.
//
// Parameters:
//   - t: the test.
//   - approve: whether Quick Connect reports the code as approved.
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

// TestJellyfinLifecycle covers adding a Jellyfin server and then testing it. The add stores only
// the token and keeps the user and device IDs as details.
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
	assert.Equal(t, "u1", acct.Extra["userId"])
	assert.True(t, strings.HasPrefix(acct.Extra["deviceId"], "gofi-"))

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den works (jellyfin).\n", out.String())
}

// TestAddJellyfinRefusals covers no user, a wrong password, a bad URL, and an unavailable secrets
// store, each of which leaves the sources unchanged.
func TestAddJellyfinRefusals(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t, true)
	sess, store, opts := fixture(t, "wrong")
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "den", server.URL, sourceflags.AddFlags{}, opts), errNoJellyfinUser)
	err := addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts)
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in to den: log in: /Users/AuthenticateByName: the server refused the user name, password or token")
	require.Error(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts), "no answers left")

	_, _, opts = fixture(t, password)
	require.EqualError(t, addJellyfin(ctx, &out, sess, "den", "jf.example", nickLogin(), opts), "log in to den: server URL must start with http:// or https://")

	store.SetDown(true)

	_, downStore, downOpts := fixture(t, password)
	downStore.SetDown(true)
	require.Error(t, addJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), downOpts))

	_, err = accounts.Find(ctx, sess.Store, "den")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// nickLogin returns the flags of a password login as nick.
//
// Returns:
//   - sourceflags.AddFlags: the flags.
func nickLogin() sourceflags.AddFlags {
	return sourceflags.AddFlags{User: "nick"}
}

// TestAddJellyfinQuickConnect covers adding a server through Quick Connect. The code to approve is
// shown, no password is asked for, and the token alone is stored. A code nobody approves in time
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
	require.ErrorIs(t, addJellyfin(ctx, &out, sess, "slow", fakeJellyfin(t, false).URL, login, opts), steps.ErrNotApproved)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// fastPlex readies opts to sign in against the fake, polling fast, and returns the flags that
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
//   - adding the only server, with its tokens kept in the secrets store and then testing it.
//   - a test after the server gave gofi a new token. plex.tv renews it for the test alone, and
//     the secrets store does not keep it.
//   - a test once plex.tv refuses the sign-in, whose failure gives the commands that link the
//     server again.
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
	assert.Equal(t, plextest.Machine, acct.Extra[tv.ExtraMachine])
	assert.ElementsMatch(t, []string{tv.FieldToken, tv.FieldAccount}, acct.Fields)

	token, err := store.Get(ctx, secrets.Item(acct.ID, tv.FieldToken))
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

	kept, err := store.Get(ctx, secrets.Item(acct.ID, tv.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, stored, kept.Reveal(), "the test keeps no renewed token")

	fake.Revoke()

	err = testAccount(ctx, &out, sess, "den", opts)
	require.ErrorIs(t, err, tv.ErrSignedOut)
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
	require.ErrorIs(t, addPlex(ctx, &out, sess, "den", fastPlex(opts, fake, "Attic"), opts), tv.ErrNoServer)
	require.NoError(t, addPlex(ctx, &out, sess, "named", fastPlex(opts, fake, "den"), opts), "names match in any case")

	slow := plextest.New(t, 1000, [2]int{1, 0})
	login := fastPlex(opts, slow, "")
	opts.Wait = 20 * time.Millisecond
	require.ErrorIs(t, addPlex(ctx, &out, sess, "slow", login, opts), steps.ErrNotApproved)

	store.SetDown(true)
	require.ErrorIs(t, addPlex(ctx, &out, sess, "down", fastPlex(opts, fake, ""), opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAdditions covers each kind's addition against the kind it signs in with:
//   - every method its flags pick is one the kind declares.
//   - every secret field of those methods has a question.
//   - every field its arguments fill is one a method takes.
//   - every field it words the refusal of when it is missing is one a method takes.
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

			declared, err := connector.Declaration(add.kind)
			require.NoError(t, err)

			taken := map[string]bool{}

			for j := range flags {
				method := add.method(&flags[j])

				named, namedErr := signin.MethodNamed(declared.Methods, method)
				require.NoError(t, namedErr)

				for _, field := range named.Fields {
					taken[field.Name] = true

					if field.Secret {
						assert.Contains(t, add.questions, field.Name, "%s asks for %s", method, field.Name)
					}
				}
			}

			for _, field := range add.args {
				assert.True(t, taken[field], "a method takes %s", field)
			}

			for field := range add.missing {
				assert.True(t, taken[field], "a method takes %s", field)
			}
		})
	}
}

// TestAdditionFill covers the fields an addition fills from the arguments and the flags:
//   - the arguments fill the fields the addition names, and the flags the user and the server.
//   - a field the method needs that they leave empty is refused.
//   - a field the method takes without, left empty, is no refusal, though the addition words one.
func TestAdditionFill(t *testing.T) {
	t.Parallel()

	add := *additionOf(accounts.KindSubsonic)
	add.missing = map[string]error{signin.FieldUser: errNoUser, signin.FieldServer: errors.New("name a server")}
	method := &signin.Method{Name: signin.MethodPassword, Label: "", Page: "", Redirect: "", Fields: []signin.Field{
		{Name: signin.FieldUser, Label: "", Secret: false, Optional: false, EditRequired: false, Kept: false},
		{Name: signin.FieldServer, Label: "", Secret: false, Optional: true, EditRequired: false, Kept: false},
	}}

	_, err := add.fill("home", method, []string{"https://music.example.com"}, &sourceflags.AddFlags{})
	require.ErrorIs(t, err, errNoUser)

	values, err := add.fill("home", method, []string{"https://music.example.com"},
		&sourceflags.AddFlags{User: "nick"})
	require.NoError(t, err, "the server may be left out")
	assert.Equal(t, map[string]string{
		signin.FieldURL: "https://music.example.com", signin.FieldUser: "nick", signin.FieldServer: "",
	}, values)
}

// TestAddSoundCloud covers adding a SoundCloud account with a pasted address.
//
// The command prints the redirect URI to register and the link. A pasted address from elsewhere is
// reported, and another is asked for. The right one finishes the sign-in, and the secrets store
// keeps the app and the refresh token.
//
// Then source test renews the sign-in and stores the new refresh token, and reports the account and
// its playlists. Then "source edit --sign-in" signs in again through the loopback listener.
//
// Last, a sign-in that SoundCloud has stopped accepting fails, and the failure gives the command
// that fixes it.
func TestAddSoundCloud(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	sess, store, _ := fixture(t)

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: []func(*soundCloudUser) string{
		func(*soundCloudUser) string { return "http://127.0.0.1:1/elsewhere?code=x&state=y" }, paste,
	}}
	opts := soundCloudOptions(fake, store, user)

	require.NoError(t, addSoundCloud(t.Context(), &out, sess, "", opts))
	assert.Contains(t, out.String(), "Register this redirect URI in your SoundCloud app:\n\n  http://127.0.0.1:")
	assert.Contains(t, out.String(), "That address does not finish the sign-in")
	assert.Contains(t, out.String(), "Added SoundCloud (SoundCloud · nick). It shows in gofi from its next start.\n")
	assertNoSoundCloudSecrets(t, out.String())

	acct, err := accounts.Find(t.Context(), sess.Store, "SoundCloud")
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, acct.Kind)
	assert.Len(t, store.Items(), 3)

	out.Reset()

	require.NoError(t, testAccount(t.Context(), &out, sess, "SoundCloud", opts))
	assert.Equal(t, "SoundCloud works (nick, 5 playlists).\n", out.String())

	kept, err := store.Get(t.Context(), secrets.Item(acct.ID, signin.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), kept.Reveal(), "the test stores the rotated refresh token")

	out.Reset()

	user.steps = []func(*soundCloudUser) string{arrive}
	edit := &edit{SignIn: true}

	err = editSource(t.Context(), &out, sess, "SoundCloud", edit, opts)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "Updated SoundCloud (SoundCloud · nick).\n")

	fake.Change(func(o *soundcloudtest.Options) { o.Revoked = true })
	fake.DropAccess()

	err = testAccount(t.Context(), &out, sess, "SoundCloud", opts)
	require.ErrorIs(t, err, source.ErrSignIn)
	assert.Contains(t, err.Error(), "gofi source edit SoundCloud --sign-in")
	assertNoSoundCloudSecrets(t, err.Error())
}

// TestAddSoundCloudRefusals covers what "source add soundcloud" refuses:
//   - a name already taken, before anything is asked.
//   - an empty client.
//   - input that ends before the sign-in is approved.
//
// It also covers source edit flags that are not SoundCloud's.
func TestAddSoundCloudRefusals(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	sess, store, _ := fixture(t)

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: nil}
	opts := soundCloudOptions(fake, store, user)

	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "local", opts),
		accounts.ErrReservedName)

	short := *opts
	short.Wait = 100 * time.Millisecond

	err := addSoundCloud(t.Context(), &out, sess, "", &short)
	require.ErrorIs(t, err, steps.ErrNotApproved)
	assert.Empty(t, store.Items())

	empty := *opts
	empty.Ask = answers("", "")
	require.EqualError(t, addSoundCloud(t.Context(), &out, sess, "", &empty), "add SoundCloud: a client ID and a client secret are needed")

	user.steps = []func(*soundCloudUser) string{paste}
	require.NoError(t, addSoundCloud(t.Context(), &out, sess, "", opts))
	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "soundcloud", opts),
		accounts.ErrExists)

	err = editSource(t.Context(), &out, sess, "SoundCloud", &edit{Google: true}, opts)
	require.ErrorIs(t, err, errEditFlag)

	store.SetDown(true)
	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "other", opts), secrets.ErrUnavailable)
}

// signInLink finds the sign-in link the command printed.
var signInLink = regexp.MustCompile(`(?m)^  (https://secure\.soundcloud\.com/authorize\?\S+)$`)

// soundCloudUser plays the user of a SoundCloud sign-in on the terminal, who gives the app's client
// ID and secret. At each address prompt, it gives the answer the next step gives.
type soundCloudUser struct {
	// t is the test.
	t *testing.T
	// fake is the fake SoundCloud.
	fake *soundcloudtest.Fake
	// out is where the command prints the link.
	out *bytes.Buffer
	// steps answer the address prompts in order.
	steps []func(user *soundCloudUser) string
}

// asker returns the asker that plays the user.
//
// Returns:
//   - secrets.Asker: the asker.
func (u *soundCloudUser) asker() secrets.Asker {
	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			switch label {
			case "Client ID: ":
				return secrets.New(soundcloudtest.ClientID), nil
			case "Client secret: ":
				return secrets.New(soundcloudtest.ClientSecret), nil
			default:
				if len(u.steps) == 0 {
					return secrets.Secret{}, errNoAnswer
				}

				step := u.steps[0]
				u.steps = u.steps[1:]

				return secrets.New(step(u)), nil
			}
		}
	}
}

// approved opens the printed link in the browser and returns the address the browser ends on.
//
// Returns:
//   - string: the address.
func (u *soundCloudUser) approved() string {
	u.t.Helper()

	all := signInLink.FindAllStringSubmatch(u.out.String(), -1)
	require.NotEmpty(u.t, all, "the link was printed: %s", u.out.String())

	// The last link printed is the sign-in that waits.
	found := all[len(all)-1]

	browser := u.fake.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(u.t.Context(), http.MethodGet, found[1], http.NoBody)
	require.NoError(u.t, err)

	resp, err := browser.Do(req)
	require.NoError(u.t, err)
	require.NoError(u.t, resp.Body.Close())

	return resp.Header.Get("Location")
}

// paste is a step that pastes the address the browser ends on.
//
// Parameters:
//   - user: the user.
//
// Returns:
//   - string: the address.
func paste(user *soundCloudUser) string {
	return user.approved()
}

// arrive is a step that sends the browser's request to the loopback listener and then presses
// enter.
//
// Parameters:
//   - user: the user.
//
// Returns:
//   - string: always empty, for an enter with nothing pasted.
func arrive(user *soundCloudUser) string {
	req, err := http.NewRequestWithContext(user.t.Context(), http.MethodGet, user.approved(), http.NoBody)
	require.NoError(user.t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(user.t, err)
	require.NoError(user.t, resp.Body.Close())

	return ""
}

// soundCloudOptions returns options that sign in to fake as user, with store.
//
// Parameters:
//   - fake: the fake to sign in to.
//   - store: the credential store.
//   - user: the user.
//
// Returns:
//   - *options: the options.
func soundCloudOptions(fake *soundcloudtest.Fake, store *secretstest.Memory, user *soundCloudUser) *options {
	return &options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask: user.asker(), HTTP: fake.Client(), Ytdlp: nil,
		Kinds: map[string]accounts.Kind{
			accounts.KindSoundCloud: soundcloud.Kind{Listen: "127.0.0.1:0", Base: ""},
		},
	}
}

// assertNoSoundCloudSecrets checks that a text has none of the fake's secrets in it.
//
// Parameters:
//   - t: the test.
//   - text: the text to check.
func assertNoSoundCloudSecrets(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
		soundcloudtest.CodePrefix, soundcloudtest.Signature,
	} {
		assert.NotContains(t, text, secret)
	}
}
