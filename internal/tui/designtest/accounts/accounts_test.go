// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"errors"
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// errTest is a failure the tests give the fakes.
var errTest = errors.New("test failure")

// TestDeclared covers handing out the declaration of a kind it declares, and refusing any other.
func TestDeclared(t *testing.T) {
	t.Parallel()

	kinds := Declared{"clips": {Name: "clips", PlaysVideos: true}}

	decl, err := kinds.Declaration("clips")
	require.NoError(t, err)
	assert.True(t, decl.PlaysVideos)

	_, err = kinds.Declaration(accounts.KindYouTube)
	require.ErrorIs(t, err, manager.ErrUnknownKind)
}

// TestAccounts covers sending each call to the fake of the server's kind. The kind picks the fake
// for a new server and the key picks it for an added one, renames included.
func TestAccounts(t *testing.T) {
	t.Parallel()

	accts, ctx := NewAccounts(t), t.Context()
	in := &signin.Inputs{Text: map[string]string{signin.FieldURL: BoardJellyfinURL}, Secrets: nil}

	flow, err := accts.Begin(ctx, accounts.KindJellyfin, signin.MethodQuickConnect, in)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindJellyfin, "", flow)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, JellyfinKey, signin.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.SignInAgain(ctx, JellyfinKey, flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, JellyfinKey, "Den", signin.MethodPassword, in)
	require.NoError(t, err)

	flow, err = accts.Begin(ctx, accounts.KindSubsonic, signin.MethodPassword, in)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindSubsonic, "", flow)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, designtest.ServerKey, signin.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.SignInAgain(ctx, designtest.ServerKey, flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, designtest.ServerKey, "Home", signin.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.Test(ctx, accounts.KindSubsonic, signin.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.TestEdit(ctx, designtest.ServerKey, signin.MethodPassword, in)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, JellyfinKey, signin.MethodQuickConnect, in)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)

	_, err = accts.EditSignIn(ctx, JellyfinKey, "Den", flow)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"start", "add", "password-again " + JellyfinKey, "relink " + JellyfinKey, "edit " + JellyfinKey + " Den",
		"start-again " + JellyfinKey, "edit-quick " + JellyfinKey,
	}, accts.Jellyfin.Calls)
	assert.Len(t, accts.Subsonic.Forms, 5)

	none := &signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: ""}, Secrets: nil}

	flow, err = accts.Begin(ctx, accounts.KindYouTube, signin.MethodNone, none)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindYouTube, "", flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, YouTubeKey, "Tubes", signin.MethodNone, none)
	require.NoError(t, err)

	_, err = accts.Kept(ctx, YouTubeKey, signin.FieldClientID)
	require.NoError(t, err)

	for _, finish := range []func(signin.Flow) error{
		func(flow signin.Flow) error {
			_, signErr := accts.SignInAgain(ctx, YouTubeKey, flow)

			return signErr
		},
		func(flow signin.Flow) error {
			_, editErr := accts.EditSignIn(ctx, YouTubeKey, "Tubes", flow)

			return editErr
		},
	} {
		flow, err = accts.BeginAgain(ctx, YouTubeKey, signin.MethodGoogle, none)
		require.NoError(t, err)

		_, err = flow.Next(ctx)
		require.NoError(t, err)
		require.NoError(t, finish(flow))
	}

	assert.Equal(t, "anonymous\nedit "+YouTubeKey+" Tubes no account\nclient "+YouTubeKey+"\nagain "+YouTubeKey+
		"\nrelink "+YouTubeKey+"\nagain "+YouTubeKey+"\nedit google "+YouTubeKey+" Tubes", accts.YouTube.Called())

	for _, key := range []string{PlexKey, SoundCloudKey} {
		_, err = accts.Rename(ctx, key, "Den")
		require.NoError(t, err)
	}

	assert.Equal(t, []string{"rename " + PlexKey + " Den"}, accts.Plex.Calls)
	assert.Contains(t, accts.SoundCloud.Called(), "rename "+SoundCloudKey+" Den")
}
