// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"errors"
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	jellyfinkind "github.com/nicholas-fedor/gofi/internal/source/kinds/jellyfin"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// errTest is a failure the tests hand the fakes.
var errTest = errors.New("test failure")

// TestAccounts covers each call reaching the fake of the server's kind: by the kind for a new
// server and by the key for one added, renames included.
func TestAccounts(t *testing.T) {
	t.Parallel()

	accts, ctx := NewAccounts(t), t.Context()
	in := &signin.Inputs{Text: map[string]string{signin.FieldURL: BoardJellyfinURL}, Secrets: nil}

	flow, err := accts.Begin(ctx, accounts.KindJellyfin, jellyfinkind.MethodQuickConnect, in)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindJellyfin, flow)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, JellyfinKey, jellyfinkind.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.SignInAgain(ctx, JellyfinKey, flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, JellyfinKey, "Den", jellyfinkind.MethodPassword, in)
	require.NoError(t, err)

	flow, err = accts.Begin(ctx, accounts.KindSubsonic, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindSubsonic, flow)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, designtest.ServerKey, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.SignInAgain(ctx, designtest.ServerKey, flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, designtest.ServerKey, "Home", subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.Test(ctx, accounts.KindSubsonic, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, err = accts.TestEdit(ctx, designtest.ServerKey, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	flow, err = accts.BeginAgain(ctx, JellyfinKey, jellyfinkind.MethodQuickConnect, in)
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

	none := &signin.Inputs{Text: map[string]string{youtubekind.FieldBrowser: ""}, Secrets: nil}

	flow, err = accts.Begin(ctx, accounts.KindYouTube, youtubekind.MethodNone, none)
	require.NoError(t, err)

	_, _, err = accts.Add(ctx, accounts.KindYouTube, flow)
	require.NoError(t, err)

	_, err = accts.Edit(ctx, YouTubeKey, "Tubes", youtubekind.MethodNone, none)
	require.NoError(t, err)

	_, err = accts.Kept(ctx, YouTubeKey, youtubekind.FieldClientID)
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
		flow, err = accts.BeginAgain(ctx, YouTubeKey, youtubekind.MethodGoogle, none)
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
