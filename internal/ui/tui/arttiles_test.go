// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// wantedOf describes the tiles a model's frame shows as their album refs and sizes, in order.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - []string: each tile as its album ref, a space and its width in cells.
func wantedOf(m *Model) []string {
	wanted := m.wantedArt()
	out := make([]string, 0, len(wanted))

	for _, want := range wanted {
		out = append(out, want.album+" "+string(rune('0'+want.size.cols/8)))
	}

	return out
}

// TestWantedArt covers the art tiles each frame shows: in the full layout the player's cover,
// and in the main panel the cover of the Now playing view, of the album detail, or of every
// loaded album card in the grid, while the album list, the Search view and the Settings view
// show none. Nothing current shows no player cover, and the compact and mini layouts show no
// cover at all, whatever view is open.
func TestWantedArt(t *testing.T) {
	t.Parallel()

	// tests lists each window size, keys and playback, and the tiles the frame shows.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed.
		keys []tea.KeyPressMsg
		// want describes the tiles, as wantedOf gives them.
		want []string
		// width is the window width.
		width int
		// height is the window height.
		height int
		// idle reports whether nothing plays.
		idle bool
	}{
		{name: "full layout", width: 120, height: 36, want: []string{coverRef + " 1"}},
		{name: "nothing playing", width: 120, height: 36, idle: true, want: []string{}},
		{name: "compact layout", width: 80, height: 24, want: []string{}},
		{name: "mini layout", width: 60, height: 12, want: []string{}},
		{
			name: "now playing view", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('o')},
			want: []string{coverRef + " 1", coverRef + " 4"},
		},
		{
			name: "compact now playing view", width: 80, height: 24, keys: []tea.KeyPressMsg{keyRune('o')},
			want: []string{},
		},
		{
			name: "compact album detail", width: 80, height: 24, keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}},
			want: []string{},
		},
		{
			name: "album detail", width: 120, height: 36, keys: []tea.KeyPressMsg{{Code: tea.KeyEnter}},
			want: []string{coverRef + " 1", coverRef + " 2"},
		},
		{
			name: "album grid", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('v')},
			want: []string{coverRef + " 1", coverRef + " 2", bareRef + " 2", "Filler\x1fx 2"},
		},
		{
			name: "search", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune('/')},
			want: []string{coverRef + " 1"},
		},
		{
			name: "settings", width: 120, height: 36, keys: []tea.KeyPressMsg{keyRune(',')},
			want: []string{coverRef + " 1"},
		},
		{
			name: "queue", width: 120, height: 36, keys: []tea.KeyPressMsg{tabPress(tabQueue)},
			want: []string{coverRef + " 1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := artModel(t, tt.width, tt.height, nil, "gofi", coverSource(t, coverAlbums(1)))

			if !tt.idle {
				landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
			}

			for _, key := range tt.keys {
				landing(t, m, key)
			}

			assert.Equal(t, tt.want, wantedOf(m))
		})
	}
}

// TestWantedArtGridScroll covers the grid's covers following its scroll position: the cards of
// the rows in view, whose albums have loaded.
func TestWantedArtGridScroll(t *testing.T) {
	t.Parallel()

	m := artModel(t, 120, 36, nil, "gofi", coverSource(t, coverAlbums(30)))
	landing(t, m, keyRune('v'))

	size := m.view.shelf.grid.size
	require.Positive(t, size.cols*size.rows)
	assert.Len(t, m.wantedArt(), size.cols*size.rows, "a full grid shows a cover per card")
	assert.Equal(t, coverRef, m.wantedArt()[0].album)

	for range size.rows {
		landing(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	wanted := m.wantedArt()
	require.NotEmpty(t, wanted)
	assert.NotEqual(t, coverRef, wanted[0].album, "the first row scrolled away")
	assert.Equal(t, theme.Background, wanted[0].bg)
}

// TestLoadArt covers loading the covers a frame shows: each from its album's source, once while
// it loads and not again once drawn, an album without a cover not again either, a source the
// TUI does not list or one without covers never, and a model without a loader asking for
// nothing.
func TestLoadArt(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	src := coverSource(t, coverAlbums(0))
	m := artModel(t, 120, 36, covers, "gofi", src)
	truecolor(t, m)

	_, cmd := m.Update(stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.NotNil(t, cmd)

	_, again := m.Update(stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	assert.Nil(t, again, "a cover in flight is not asked for again")

	drain(t, m, cmd)
	assert.Equal(t, []string{"local/" + coverRef}, covers.loads)
	assert.Same(t, src.Art, covers.srcs[0], "the cover comes from the album's own source")

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, bareRef)))
	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, bareRef)))
	assert.Equal(t, []string{"local/" + coverRef, "local/" + bareRef}, covers.loads,
		"a drawn cover and an album without one are not loaded again")

	landing(t, m, stateMsg(playingAlbum("navidrome:3", coverRef)))
	assert.Len(t, covers.loads, 2, "a source the TUI does not list has no covers")

	bare := coverSource(t, coverAlbums(0))
	bare.Art = nil
	none := artModel(t, 120, 36, covers, "gofi", bare)
	truecolor(t, none)
	landing(t, none, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	assert.Len(t, covers.loads, 2, "a source without covers keeps the placeholder")

	unloaded := artModel(t, 120, 36, nil, "gofi", src)
	truecolor(t, unloaded)
	assert.Nil(t, unloaded.loadArt())
}

// TestLoadArtRetriesFailedCover covers a cover that failed to load for another reason than the
// album having none: the tile keeps the placeholder, the next frames do not ask again while the
// wait lasts, and the frame after the wait asks again and draws the cover.
func TestLoadArtRetriesFailedCover(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	covers.err = errOffline
	m := artModel(t, 120, 36, covers, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, m)

	clock := time.Unix(1_000, 0)
	m.view.artwork.now = func() time.Time { return clock }

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.Equal(t, []string{"local/" + coverRef}, covers.loads)

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	assert.Len(t, covers.loads, 1, "the cover is not asked again while it waits")

	covers.err = nil
	clock = clock.Add(coverRetryWait)

	landing(t, m, stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	assert.Len(t, covers.loads, 2, "the cover is asked again once the wait is over")
	assert.Equal(t, 1, m.view.artwork.memo.count(), "and draws")
}

// TestLoadArtNewTheme covers a theme that changes while a cover loads: the load of the old
// theme is dropped when it lands, and the cover loads again over the new theme's panel.
func TestLoadArtNewTheme(t *testing.T) {
	t.Parallel()

	covers := knownCovers()
	m := artModel(t, 120, 36, covers, "gofi", coverSource(t, coverAlbums(0)))
	truecolor(t, m)

	_, stale := m.Update(stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.NotNil(t, stale)

	m.opts.Theme = "catppuccin"
	m.repaint()

	_, fresh := m.Update(stateMsg(playingAlbum(sources.LocalKey, coverRef)))
	require.NotNil(t, fresh, "the new theme asks for the cover again")

	drain(t, m, stale)
	assert.Zero(t, m.view.artwork.memo.count(), "the old theme's cover is dropped")

	drain(t, m, fresh)
	assert.Equal(t, 1, m.view.artwork.memo.count())
	assert.Len(t, covers.loads, 2)

	surface, ok := m.palette.theme.RGB(theme.Surface)
	require.True(t, ok)

	key, ok := m.view.artwork.key(sources.LocalKey, coverRef, playerTile(), surface)
	require.True(t, ok)

	_, drawn := m.view.artwork.memo.get(key)
	assert.True(t, drawn, "the cover is drawn over the new theme's panel")
	assert.True(t, slices.Contains(covers.ctxErrs, nil))
}
