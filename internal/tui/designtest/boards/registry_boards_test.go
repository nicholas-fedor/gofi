// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestCountKind covers what the sidebar counts in each view.
//
// The sidebar counts the kind each library view lists, and albums in the views that list no one
// kind. It also counts albums while a view shows in the open one's place. The local files list
// 1,046 albums, 336 artists, and 8,412 tracks, and keep no playlists.
func TestCountKind(t *testing.T) {
	t.Parallel()

	// tests lists the keys that open a view with the count the sidebar shows for Local, or "" for
	// none.
	tests := []struct {
		name     string
		expected string
		keys     []string
	}{
		{name: "artists", keys: []string{panelview.TabArtists.Key()}, expected: "336"},
		{name: "albums", keys: []string{panelview.TabAlbums.Key()}, expected: "1,046"},
		{name: "tracks", keys: []string{panelview.TabTracks.Key()}, expected: "8,412"},
		{name: "playlists", keys: []string{panelview.TabPlaylists.Key()}, expected: ""},
		{name: "queue", keys: []string{panelview.TabQueue.Key()}, expected: "1,046"},
		{name: "radio", keys: []string{panelview.TabRadio.Key()}, expected: "1,046"},
		{name: "sources", keys: []string{panelview.TabSources.Key()}, expected: "1,046"},
		{name: "search", keys: []string{panelview.TabArtists.Key(), keymap.Search}, expected: "1,046"},
		{name: "now playing", keys: []string{panelview.TabTracks.Key(), keymap.NowPlaying}, expected: "1,046"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			counted := func(t *testing.T, board string, width, height int) *rig.Rig {
				t.Helper()

				srcs := designSources()
				local := designSource(&library.TracksBrowser{
					Browser: srcs[0].Browser, Err: nil, Listing: library.BoardTracks(), Queries: nil,
					Total: library.TracksTotal,
				}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)
				local.Artists = library.ArtistsBoard()
				srcs[0] = local

				r := openBoard(t, board, width, height, designConfig(t, srcs))
				r.Press(tt.keys...)

				return r
			}

			rows := strings.Split(drawn(t, counted, "albums-120x36-playing", 120, 36, nil).Plain(), "\n")
			entry := string([]rune(rows[12])[:layout.SidebarWidth])

			before, count, found := strings.Cut(strings.Trim(entry, "│ "), localName)
			require.True(t, found, "%q is Local's row", entry)
			assert.Contains(t, before, "●")
			assert.Equal(t, tt.expected, strings.TrimSpace(count))
		})
	}
}
