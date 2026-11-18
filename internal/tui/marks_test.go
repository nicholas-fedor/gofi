// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Copy of the favorites' toasts, as the favorites toasts legend words them.
const (
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
)

// TestPlaylistDetailMarkKeys covers the keys the marks ask about for the Playlists view: the
// tracks of its detail while it shows, and none of its videos before it opens.
func TestPlaylistDetailMarkKeys(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))

	video := favorites.TrackKey(lister.videos[0].Source, lister.videos[0].Ref)
	assert.NotContains(t, m.view.marked(), video)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Contains(t, m.view.marked(), video)
}

// toastTitles returns the titles of the toasts that show.
func toastTitles(m *Model) []string {
	titles := make([]string, 0, len(m.view.toasts.Shown()))
	for _, each := range m.view.toasts.Shown() {
		titles = append(titles, each.Title+" | "+each.Body)
	}

	return titles
}
