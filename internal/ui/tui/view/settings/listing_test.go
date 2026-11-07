// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// TestListing covers what the caller reads of the view: the breadcrumb's section, the theme
// under the cursor and none in an empty list, the music folders, and how a service is linked.
func TestListing(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-scrobbling-120x36")
	assert.Equal(t, "Scrobbling", state.Crumb())

	current, ok := state.Current()
	require.True(t, ok)
	assert.Equal(t, "gofi-dark", current.ID)

	_, ok = newSettingsRig(t, nil, theme.Pick{Name: "gofi", Mode: theme.ModeAuto}).state.Current()
	assert.False(t, ok, "an empty list has no theme under the cursor")

	assert.Equal(t, []string{filepath.Join(xdg.Home, "Music"), designtest.BoardNASFolder}, state.Folders())

	status := state.Link(scrobble.ListenBrainz)
	assert.True(t, status.Linked)
	assert.Equal(t, designtest.BoardUser, status.User)
	assert.Zero(t, status.Queued)

	assert.False(t, state.Link(scrobble.Lastfm).Linked)
}
