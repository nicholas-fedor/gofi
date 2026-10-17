// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// signInLink finds the sign-in link the command printed.
var signInLink = regexp.MustCompile(`(?m)^  (https://secure\.soundcloud\.com/authorize\?\S+)$`)

// soundCloudUser plays the user of a SoundCloud sign-in on the terminal: it gives the app's
// client ID and secret, and at each address prompt, the answer the next step gives.
type soundCloudUser struct {
	// t is the test.
	t *testing.T
	// fake is the fake SoundCloud.
	fake *soundcloudtest.Fake
	// out is where the command prints the link.
	out *bytes.Buffer
	// steps answer the address prompts in turn.
	steps []func(user *soundCloudUser) string
}

// fastSoundCloud is a sign-in that listens on a free port.
func fastSoundCloud() *SoundCloudLogin {
	return &SoundCloudLogin{Listen: "127.0.0.1:0", Wait: 0}
}

// asker returns the asker that plays the user.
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
func paste(user *soundCloudUser) string {
	return user.approved()
}

// arrive is a step that lets the browser reach the loopback listener, then presses enter.
func arrive(user *soundCloudUser) string {
	req, err := http.NewRequestWithContext(user.t.Context(), http.MethodGet, user.approved(), http.NoBody)
	require.NoError(user.t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(user.t, err)
	require.NoError(user.t, resp.Body.Close())

	return ""
}

// soundCloudOptions returns options that sign in to fake as user, with store.
func soundCloudOptions(fake *soundcloudtest.Fake, store *secretstest.Memory, user *soundCloudUser) *Options {
	return &Options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask: user.asker(), HTTP: fake.Client(), Ytdlp: nil, YouTube: nil,
	}
}

// assertNoSoundCloudSecrets checks that a text holds none of the fake's secrets.
func assertNoSoundCloudSecrets(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
		soundcloudtest.CodePrefix, soundcloudtest.Signature,
	} {
		assert.NotContains(t, text, secret)
	}
}

// TestAddSoundCloud covers adding a SoundCloud account with a pasted address: the command
// prints the redirect URI to register and the link, a pasted address from elsewhere is reported
// and another asked for, the right one finishes the sign-in, and the secrets store keeps the app
// and the refresh token. Then source test renews the sign-in, stores the new refresh token and
// names the account and its playlists, source edit --sign-in signs in again through the
// loopback listener, and a sign-in SoundCloud no longer takes names the command that fixes it.
func TestAddSoundCloud(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	sess, store, _ := fixture(t)

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: []func(*soundCloudUser) string{
		func(*soundCloudUser) string { return "http://127.0.0.1:1/elsewhere?code=x&state=y" }, paste,
	}}
	opts := soundCloudOptions(fake, store, user)

	require.NoError(t, AddSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), opts))
	assert.Contains(t, out.String(), "Register this redirect URI in your SoundCloud app:\n\n  http://127.0.0.1:")
	assert.Contains(t, out.String(), "That address does not finish the sign-in")
	assert.Contains(t, out.String(), "Added SoundCloud (SoundCloud · nick). It shows in gofi from its next start.\n")
	assertNoSoundCloudSecrets(t, out.String())

	acct, err := accounts.Find(t.Context(), sess.Store, soundcloud.Name)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, acct.Kind)
	assert.Len(t, store.Items(), 3)

	out.Reset()

	require.NoError(t, Test(t.Context(), &out, sess, soundcloud.Name, opts))
	assert.Equal(t, "SoundCloud works (nick, 5 playlists).\n", out.String())

	kept, err := store.Get(t.Context(), secrets.Item(acct.ID, soundcloud.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), kept.Reveal(), "the test stores the rotated refresh token")

	out.Reset()

	user.steps = []func(*soundCloudUser) string{arrive}
	edit := &Edit{SignIn: true}

	err = EditSource(t.Context(), &out, sess, soundcloud.Name, edit, opts)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "Updated SoundCloud (SoundCloud · nick).\n")

	fake.Change(func(o *soundcloudtest.Options) { o.Revoked = true })
	fake.DropAccess()

	err = Test(t.Context(), &out, sess, soundcloud.Name, opts)
	require.ErrorIs(t, err, sources.ErrSignIn)
	assert.Contains(t, err.Error(), "gofi source edit SoundCloud --sign-in")
	assertNoSoundCloudSecrets(t, err.Error())
}

// TestAddSoundCloudRefusals covers what source add soundcloud refuses: a name already taken
// before anything is asked, an empty client, and input that ends before the sign-in is
// approved, and source edit flags that are not SoundCloud's.
func TestAddSoundCloudRefusals(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	sess, store, _ := fixture(t)

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: nil}
	opts := soundCloudOptions(fake, store, user)

	require.ErrorIs(t, AddSoundCloud(t.Context(), &out, sess, "local", fastSoundCloud(), opts),
		accounts.ErrReservedName)

	short := &SoundCloudLogin{Listen: "127.0.0.1:0", Wait: 100 * time.Millisecond}

	err := AddSoundCloud(t.Context(), &out, sess, "", short, opts)
	require.ErrorIs(t, err, ErrNotApproved)
	assert.Empty(t, store.Items())

	empty := *opts
	empty.Ask = answers("", "")
	require.ErrorIs(t, AddSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), &empty), soundcloud.ErrNoClient)

	user.steps = []func(*soundCloudUser) string{paste}
	require.NoError(t, AddSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), opts))
	require.ErrorIs(t, AddSoundCloud(t.Context(), &out, sess, "soundcloud", fastSoundCloud(), opts),
		accounts.ErrExists)

	err = EditSource(t.Context(), &out, sess, soundcloud.Name, &Edit{Google: true}, opts)
	require.ErrorIs(t, err, ErrEditFlag)

	store.SetDown(true)
	require.ErrorIs(t, AddSoundCloud(t.Context(), &out, sess, "other", fastSoundCloud(), opts), secrets.ErrUnavailable)
}

// TestTestSource covers source test's sessions: a SoundCloud test takes the instance lock, which
// a running gofi holds, and runs once gofi is gone, while other sources test beside it.
func TestTestSource(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	dir := t.TempDir()

	sess, err := session.Open(t.Context(), dir)
	require.NoError(t, err)

	store := secretstest.NewMemory()

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: []func(*soundCloudUser) string{paste}}
	opts := soundCloudOptions(fake, store, user)

	require.NoError(t, AddSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), opts))

	optsFor := func(*session.Session) *Options { return opts }

	err = TestSource(t.Context(), &out, dir, soundcloud.Name, optsFor)
	require.ErrorIs(t, err, ErrTestWhileRunning)

	err = TestSource(t.Context(), &out, dir, "nothing", optsFor)
	require.ErrorIs(t, err, accounts.ErrNoAccount, "other names test beside the running gofi")

	require.NoError(t, sess.Close())

	out.Reset()

	require.NoError(t, TestSource(t.Context(), &out, dir, soundcloud.Name, optsFor))
	assert.True(t, strings.HasPrefix(out.String(), "SoundCloud works (nick, "))
}
