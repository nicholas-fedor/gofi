// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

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

// TestTestSource covers source test's sessions. A SoundCloud test needs the instance lock and waits
// for a running gofi to be gone, while other sources test beside it.
func TestTestSource(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	rootFlags := &root.Flags{DataDir: storetest.DataDir(t)}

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

	err = testSource(cmd, rootFlags, "SoundCloud", optsFor)
	require.ErrorIs(t, err, errTestWhileRunning)
	assert.Equal(t, errTestWhileRunning.Error(), err.Error(), "the refusal is the whole message")

	err = testSource(cmd, rootFlags, "nothing", optsFor)
	require.ErrorIs(t, err, accounts.ErrNoAccount, "other names test beside the running gofi")

	require.NoError(t, sess.Close())

	out.Reset()

	require.NoError(t, testSource(cmd, rootFlags, "SoundCloud", optsFor))
	assert.True(t, strings.HasPrefix(out.String(), "SoundCloud works (nick, "))
}

// TestTestYouTubeFails covers testing a YouTube source whose yt-dlp is gone.
func TestTestYouTubeFails(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)

	var out bytes.Buffer

	require.NoError(t, addYouTube(t.Context(), &out, sess, "", noAccount(), youTubeOptions(t, installed(t))))

	gone := youTubeOptions(t, ytdlptest.Missing())
	gone.Kinds = map[string]accounts.Kind{
		accounts.KindYouTube: describing(youtube.Kind{Ytdlp: ytdlptest.Missing()}, "", toolchain.ErrNoYtdlp, func(secrets.Store) {}),
	}

	err := testAccount(t.Context(), &out, sess, "YouTube", gone)
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
	assert.Contains(t, err.Error(), "install yt-dlp")
}

// TestTestedServerLinks covers the hint for a server whose sign-in is refused. A server of a kind
// that declares the link method gets the commands that link it again, whatever the kind's name. A
// kind named plex that declares no link method gets no hint.
func TestTestedServerLinks(t *testing.T) {
	t.Parallel()

	link := signin.Method{Name: signin.MethodLink, Label: "Link", Page: "", Redirect: "", Fields: nil}
	refused := fmt.Errorf("check: %w", source.ErrSignIn)

	var out bytes.Buffer

	linking := &accounts.Declaration{Name: "approves", Methods: []signin.Method{link}}
	err := testedServer(&out, &accounts.Account{Kind: "approves", Name: "den"}, linking, &signin.Result{}, refused)
	require.ErrorIs(t, err, source.ErrSignIn)
	assert.Contains(t, err.Error(), "(run gofi source remove den, then gofi source add approves den)")

	coded := &accounts.Declaration{Name: accounts.KindPlex}
	err = testedServer(&out, &accounts.Account{Kind: accounts.KindPlex, Name: "den"}, coded, &signin.Result{}, refused)
	require.ErrorIs(t, err, source.ErrSignIn)
	assert.NotContains(t, err.Error(), "gofi source add")
}

// TestTestedSignIn covers the hint for a source whose sign-in is refused, by what its kind
// declares.
//
// A kind that takes --sign-in, whatever its name, names the command that signs in again. A kind
// whose test runs beside a running gofi points to its card in the Sources view too. A kind that
// takes no sign-in method gets no such hint.
func TestTestedSignIn(t *testing.T) {
	t.Parallel()

	refused := fmt.Errorf("check: %w", source.ErrSignIn)

	tests := []struct {
		name   string
		kind   string
		want   string
		not    string
		edit   []string
		renews bool
	}{
		{
			name: "app", kind: "approves", edit: []string{signin.FieldURL, signin.MethodApp}, renews: true,
			want: "test den: check: sign in again (sign in again with gofi source edit den --sign-in)",
			not:  "Sources view",
		},
		{
			name: "youtube", kind: "devices", edit: []string{signin.MethodGoogle}, renews: false,
			want: "(sign in again on its card in gofi's Sources view, or run gofi source edit den --sign-in)",
			not:  "",
		},
		{
			name: "none", kind: "approves", edit: []string{signin.FieldURL}, renews: false, want: "log in to den",
			not: "--sign-in",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			decl := &accounts.Declaration{Name: tt.kind, EditFields: tt.edit, RenewsOnCheck: tt.renews}
			err := tested(&out, &accounts.Account{Kind: tt.kind, Name: "den"}, decl, &signin.Result{}, refused)
			require.ErrorIs(t, err, source.ErrSignIn)
			assert.Contains(t, err.Error(), tt.want)

			if tt.not != "" {
				assert.NotContains(t, err.Error(), tt.not)
			}
		})
	}
}
