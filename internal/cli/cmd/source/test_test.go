// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/mocks"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
)

// TestReadOnlySecrets covers the credentials source test reads. A check and a read reach the
// store. A renewed credential is dropped without reaching it, and a delete is refused without
// reaching it. The mock expects only the check and the read, so a write that got through fails
// the test.
func TestReadOnlySecrets(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := mocks.NewMockStore(t)
	store.EXPECT().Check(mock.Anything).Return(secrets.ErrUnavailable).Once()
	store.EXPECT().Get(mock.Anything, "source.1.token").Return(secrets.New("stored"), nil).Once()

	lent := readOnlySecrets{store: store}

	require.ErrorIs(t, lent.Check(ctx), secrets.ErrUnavailable)

	value, err := lent.Get(ctx, "source.1.token")
	require.NoError(t, err)
	assert.Equal(t, "stored", value.Reveal())

	require.NoError(t, lent.Set(ctx, map[string]secrets.Secret{"source.1.token": secrets.New("renewed")}), "a renewal still works")
	require.ErrorIs(t, lent.Delete(ctx, "source.1.token"), errChangesNoCredential)
}

// TestUnknownSource covers test and remove naming a source that does not exist, and the secrets
// store being down for an existing one.
func TestUnknownSource(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, testAccount(ctx, &out, sess, "nope", opts), accounts.ErrNoAccount)
	require.ErrorIs(t, removeSource(ctx, &out, sess, "nope", opts), accounts.ErrNoAccount)

	require.NoError(t, addSubsonic(ctx, &out, sess, "home", server.URL, sourceflags.AddFlags{User: "nick"}, opts))

	store.SetDown(true)
	require.ErrorIs(t, testAccount(ctx, &out, sess, "home", opts), secrets.ErrUnavailable)
	require.ErrorIs(t, removeSource(ctx, &out, sess, "home", opts), secrets.ErrUnavailable)

	store.SetDown(false)
	server.Close()
	require.Error(t, testAccount(ctx, &out, sess, "home", opts))
}

// TestTestSource covers source test's sessions. A SoundCloud test takes the instance lock, which
// a running gofi holds. It runs once gofi is gone. Other sources test beside the running gofi.
func TestTestSource(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	rootFlags := &root.Flags{DataDir: t.TempDir()}

	sess, err := session.Open(t.Context(), rootFlags.DataDir)
	require.NoError(t, err)

	store := secretstest.NewMemory()

	var out bytes.Buffer

	user := &soundCloudUser{t: t, fake: fake, out: &out, steps: []func(*soundCloudUser) string{paste}}
	opts := soundCloudOptions(fake, store, user)

	require.NoError(t, addSoundCloud(t.Context(), &out, sess, "", opts))

	optsFor := func(*session.Session) *options { return opts }
	cmd := &cobra.Command{Use: "source"}
	cmd.SetContext(t.Context())
	cmd.SetOut(&out)

	err = testSource(cmd, rootFlags, soundcloudkind.Name, optsFor)
	require.ErrorIs(t, err, errTestWhileRunning)
	assert.Equal(t, errTestWhileRunning.Error(), err.Error(), "the refusal is the whole message")

	err = testSource(cmd, rootFlags, "nothing", optsFor)
	require.ErrorIs(t, err, accounts.ErrNoAccount, "other names test beside the running gofi")

	require.NoError(t, sess.Close())

	out.Reset()

	require.NoError(t, testSource(cmd, rootFlags, soundcloudkind.Name, optsFor))
	assert.True(t, strings.HasPrefix(out.String(), "SoundCloud works (nick, "))
}

// TestTestYouTubeFails covers testing a YouTube source whose yt-dlp is gone.
func TestTestYouTubeFails(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)

	var out bytes.Buffer

	require.NoError(t, addYouTube(t.Context(), &out, sess, "", noAccount(), youTubeOptions(t, answering("1", nil))))

	gone := youTubeOptions(t, nil)
	gone.Connector = manager.NewConnector(map[string]accounts.Kind{
		accounts.KindYouTube: describing(youTubeKind(false, 0), "", youtubekind.ErrNoYtdlp, func(secrets.Store) {}),
	})

	err := testAccount(t.Context(), &out, sess, youTubeName, gone)
	require.ErrorIs(t, err, youtubekind.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")
}
