// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// noCovers has loaded no cover.
type noCovers struct{}

// The fake serves the view's frame.
var _ view.Covers = noCovers{}

// Cover returns no cover, so the placeholder shows.
func (noCovers) Cover(string, string, artwork.TileSize, color.Color) *artwork.Tile { return nil }

// twoSourcesRig returns the view open on the Navidrome server, with YouTube after it in its
// source menu.
func twoSourcesRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t, nil, serverSource(youtubeLister()), youtubeSource(youtubeLister()))
	r.open(t)

	return r
}

// TestSources covers the source side of the view's pickers: the sources that keep playlists with
// their status and count, the one listed, and a pick or a step listing another in the view alone.
func TestSources(t *testing.T) {
	t.Parallel()

	r := twoSourcesRig(t)
	r.listed[1].Status, r.listed[1].Count, r.listed[1].Counted = source.StatusOffline, 14, true
	side := sources{state: r.s}

	assert.Equal(t, []view.Choice{
		{Key: designtest.ServerKey, Name: "Navidrome", Host: "", Count: 0, Status: 0, Counted: false},
		{Key: designtest.YouTubeKey, Name: "YouTube", Host: "", Count: 14, Status: source.StatusOffline, Counted: true},
	}, side.Choices())
	assert.Equal(t, designtest.ServerKey, side.Listed())

	settle(t, r.s, side.Step(1))
	assert.Equal(t, designtest.YouTubeKey, r.s.SourceKey())

	settle(t, r.s, side.Choose(designtest.ServerKey))
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())
}

// TestSourceMenu covers the view's source menu. ctrl+s opens it while the listing shows, and enter
// lists the source under its cursor. ] steps to the next source. While the detail shows, ctrl+s
// is left to the TUI. The menu hangs over the panel, and an empty panel or the view opening
// again closes it.
func TestSourceMenu(t *testing.T) {
	t.Parallel()

	r := twoSourcesRig(t)

	_, took := r.s.Key(keymap.SourceMenu, "")
	require.True(t, took)
	require.True(t, r.s.Menu())

	pal := designtest.Palette(t)
	cv := canvas.New(fullWidth, fullHeight, pal.Base)
	frame := view.Frame{Playback: new(designtest.YouTubePlayback()), Marks: favoriteRefs{}, Control: nil, Covers: noCovers{}}
	r.s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, pal)
	assert.Contains(t, cv.Plain(), "YouTube", "the menu lists the sources")
	assert.True(t, zoneTags(cv)[menu.ItemZone{Menu: menu.Sources, Index: 1}])

	_, _ = r.s.Key(keymap.Down, "")
	cmd, _ := r.s.Key(keymap.Enter, "")
	settle(t, r.s, cmd)
	assert.Equal(t, designtest.YouTubeKey, r.s.SourceKey())
	assert.False(t, r.s.Menu())

	cmd, took = r.s.Key(keymap.NextSource, "")
	require.True(t, took)
	settle(t, r.s, cmd)
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())

	_, _ = r.s.Key(keymap.SourceMenu, "")
	assert.Nil(t, r.s.Resize(layout.Rect{}))
	assert.False(t, r.s.Menu())

	_, _ = r.s.Key(keymap.SourceMenu, "")
	r.s.Open()
	assert.False(t, r.s.Menu())

	r.s.Resize(layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight})
	r.openAt(t, 0)

	_, took = r.s.Key(keymap.SourceMenu, "")
	assert.False(t, took, "the detail has no source picker")
}

// TestFocusedRow covers the row the shared keys act on: a favorite of Favorites, which takes the
// favorite's kind, and none while the listing shows.
func TestFocusedRow(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)

	row, ok := r.s.Focused()
	require.True(t, ok)
	require.NotNil(t, row.Favorite)
	assert.Equal(t, row.Favorite.Kind, row.Kind)

	r.s.Close()

	_, ok = r.s.Focused()
	assert.False(t, ok)
}
