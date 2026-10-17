// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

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

	require.NoError(t, addSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), opts))
	assert.Contains(t, out.String(), "Register this redirect URI in your SoundCloud app:\n\n  http://127.0.0.1:")
	assert.Contains(t, out.String(), "That address does not finish the sign-in")
	assert.Contains(t, out.String(), "Added SoundCloud (SoundCloud · nick). It shows in gofi from its next start.\n")
	assertNoSoundCloudSecrets(t, out.String())

	acct, err := accounts.Find(t.Context(), sess.Store, soundcloud.Name)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, acct.Kind)
	assert.Len(t, store.Items(), 3)

	out.Reset()

	require.NoError(t, testAccount(t.Context(), &out, sess, soundcloud.Name, opts))
	assert.Equal(t, "SoundCloud works (nick, 5 playlists).\n", out.String())

	kept, err := store.Get(t.Context(), secrets.Item(acct.ID, soundcloud.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), kept.Reveal(), "the test stores the rotated refresh token")

	out.Reset()

	user.steps = []func(*soundCloudUser) string{arrive}
	edit := &edit{SignIn: true}

	err = editSource(t.Context(), &out, sess, soundcloud.Name, edit, opts)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "Updated SoundCloud (SoundCloud · nick).\n")

	fake.Change(func(o *soundcloudtest.Options) { o.Revoked = true })
	fake.DropAccess()

	err = testAccount(t.Context(), &out, sess, soundcloud.Name, opts)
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

	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "local", fastSoundCloud(), opts),
		accounts.ErrReservedName)

	short := &soundCloudLogin{Listen: "127.0.0.1:0", Wait: 100 * time.Millisecond}

	err := addSoundCloud(t.Context(), &out, sess, "", short, opts)
	require.ErrorIs(t, err, errNotApproved)
	assert.Empty(t, store.Items())

	empty := *opts
	empty.Ask = answers("", "")
	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), &empty), soundcloud.ErrNoClient)

	user.steps = []func(*soundCloudUser) string{paste}
	require.NoError(t, addSoundCloud(t.Context(), &out, sess, "", fastSoundCloud(), opts))
	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "soundcloud", fastSoundCloud(), opts),
		accounts.ErrExists)

	err = editSource(t.Context(), &out, sess, soundcloud.Name, &edit{Google: true}, opts)
	require.ErrorIs(t, err, errEditFlag)

	store.SetDown(true)
	require.ErrorIs(t, addSoundCloud(t.Context(), &out, sess, "other", fastSoundCloud(), opts), secrets.ErrUnavailable)
}
