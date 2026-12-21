// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestLastfm covers the fake starting a sign-in with its link or its failure. It also covers
// linking the boards' account or failing, and holding a wait until its context ends.
func TestLastfm(t *testing.T) {
	t.Parallel()

	linker := NewLastfm()

	flow, err := linker.Begin(t.Context(), "lastfm", "api-account", nil)
	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.Equal(t, BoardPage, prompt.URL)
	require.NoError(t, flow.Close())

	user, err := linker.Link(t.Context(), "lastfm", flow)
	require.NoError(t, err)
	assert.Equal(t, BoardUser, user)

	linker.StartErr, linker.WaitErr = errTest, errTest

	_, err = linker.Begin(t.Context(), "lastfm", "api-account", nil)
	require.ErrorIs(t, err, errTest)

	_, err = linker.Link(t.Context(), "lastfm", flow)
	require.ErrorIs(t, err, errTest)

	linker.Hold = true

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = linker.Link(ctx, "lastfm", flow)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, BoardUser, LastfmAccount().User)
}

// TestScrobbler covers the linker reporting the links it was given, unlinking a service, and
// signing in to Last.fm as the boards' account.
func TestScrobbler(t *testing.T) {
	t.Parallel()

	linker := NewScrobbler(BoardLinks())

	statuses, err := linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, BoardLinks(), statuses)

	require.NoError(t, linker.UnlinkScrobble(t.Context(), "listenbrainz"))
	assert.Equal(t, []string{"listenbrainz"}, linker.Unlinked)

	flow, err := linker.Begin(t.Context(), "lastfm", "api-account", nil)
	require.NoError(t, err)

	user, err := linker.Link(t.Context(), "lastfm", flow)
	require.NoError(t, err)
	assert.Equal(t, BoardUser, user)
}
