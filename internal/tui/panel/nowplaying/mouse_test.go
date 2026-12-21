// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestZones covers the zones of the board's view, each from the info column as far as its text:
//   - the title, whose right click opens the menu of what plays.
//   - the artist and the album line, which link to them when the track's source gives their refs.
//     The album's link puts the cursor on the track.
//   - the Source and Scrobble rows, from their labels to their ends.
//   - the up next heading, and each up next entry's row to the panel's end, holding the entry's ID
//     so a double-click plays it.
//
// A track whose source gives no refs links neither its artist nor its album.
func TestZones(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	item := &st.Queue[st.Index()].Item
	item.ArtistRef, item.AlbumRef = "ar-9", "al-7"
	zones := nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Zones()
	next := st.UpNext()

	// tests lists each row of a link with its zone and how wide the zone is.
	tests := []struct {
		// tag is the zone's tag.
		tag any
		// row is where the link shows on the frame.
		row int
		// width is how many cells it takes.
		width int
	}{
		{tag: trackZone{}, row: 3, width: canvas.Width(item.Title)},
		{tag: artistZone{artist: catalog.Artist{Source: item.Source, Ref: "ar-9", Name: "Massive Attack"}}, row: 4, width: 14},
		{
			tag: albumZone{open: view.OpenAlbumMsg{Album: catalog.Album{
				Source: item.Source, Ref: "al-7", Title: "Mezzanine", Artist: "Massive Attack", ArtistRef: "ar-9",
				Year: 1998,
			}, Track: item.Ref}},
			row: 5, width: 32,
		},
		{tag: sourceZone{key: item.Source}, row: 9, width: 38},
		{tag: scrobbleZone{}, row: 11, width: 37},
		{tag: upNextHeadZone{}, row: 14, width: 7},
	}

	for _, tt := range tests {
		zone, ok := zones.At(nowViewTextCol, tt.row)
		require.True(t, ok, "row %d", tt.row)
		assert.Equal(t, tt.tag, zone.Tag, "row %d", tt.row)
		assert.Equal(t, tt.width, zone.Cells.Width, "row %d", tt.row)
	}

	for i := range upNextMax {
		zone, ok := zones.At(nowViewTextCol, 15+i)
		require.True(t, ok, "entry %d", i+1)
		assert.Equal(t, upNextZone{ID: next[i].ID}, zone.Tag)
		assert.Equal(t, nowViewBoardWidth-nowViewTextCol-style.BorderCells, zone.Cells.Width, "entry %d", i+1)
	}

	item.ArtistRef, item.AlbumRef = "", ""
	bare := nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Zones()

	for _, row := range []int{4, 5} {
		_, ok := bare.At(nowViewTextCol, row)
		assert.False(t, ok, "row %d", row)
	}
}

// TestClick covers what a click on each link requests the TUI to open, and a click on any other
// zone requesting nothing.
func TestClick(t *testing.T) {
	t.Parallel()

	s := &State{}
	artist := catalog.Artist{Source: "subsonic:3", Ref: "ar-9", Name: "Massive Attack"}
	album := catalog.Album{Source: "subsonic:3", Ref: "al-7", Title: "Mezzanine"}
	open := view.OpenAlbumMsg{Album: album, Track: "tr-2"}

	// tests lists each zone with the ask a click on it sends.
	tests := []struct {
		// name names the case.
		name string
		// tag is the zone's tag.
		tag any
		// want is the ask.
		want tea.Msg
	}{
		{name: "artist", tag: artistZone{artist: artist}, want: view.OpenArtistMsg{Artist: artist}},
		{name: "album", tag: albumZone{open: open}, want: open},
		{name: "source", tag: sourceZone{key: "subsonic:3"}, want: view.FocusSourceMsg{Key: "subsonic:3"}},
		{name: "scrobble", tag: scrobbleZone{}, want: view.OpenSettingsMsg{Section: view.SettingsScrobbling}},
		{name: "up next heading", tag: upNextHeadZone{}, want: view.OpenTabMsg{Tab: view.TabQueue}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd, ok := s.Click(tt.tag)
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Equal(t, tt.want, cmd())
		})
	}

	cmd, ok := s.Click(upNextZone{ID: 1})
	assert.False(t, ok, "an up next entry takes a double-click")
	assert.Nil(t, cmd)
}

// TestPageClicks covers a click on a page button showing its page, the lyrics page asking for the
// lyrics, and the wheel over the lyrics scrolling lyrics that are not synced, while it turns over
// no other zone.
func TestPageClicks(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	asked := 0
	s := lyricsPart(t, &st, func(context.Context, *catalog.Track) (catalog.Lyrics, error) {
		return plainLyrics(40), nil
	}, &asked)
	_ = s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 28})

	cmd, ok := s.Click(pageZone{page: pageLyrics})
	require.True(t, ok)
	settle(s, cmd)
	assert.Equal(t, pageLyrics, s.page)
	assert.Equal(t, 1, asked)

	_, ok = s.Scroll(lyricsZone{}, keymap.Down)
	require.True(t, ok)
	assert.Equal(t, 1, s.words.scroll)

	_, ok = s.Scroll(trackZone{}, keymap.Down)
	assert.False(t, ok, "the wheel turns over no other zone")

	cmd, ok = s.Click(pageZone{page: pageDetails})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, pageDetails, s.page)
}

// TestContext covers a right click on the title, the artist, the album, or the source line giving
// the menu of what plays, and on any other zone, or with nothing playing, giving none.
func TestContext(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	s := partOf(t, &st, viewmocks.NewMockPlayer(t))
	want, _, playing := view.PlayingMenu(&st)
	require.True(t, playing)

	for _, tag := range []any{trackZone{}, artistZone{}, albumZone{}, sourceZone{key: "local"}} {
		own, cmd, ok := s.Context(tag)
		require.True(t, ok, "%T", tag)
		assert.Nil(t, cmd)
		assert.Equal(t, want, own, "%T", tag)
	}

	_, _, ok := s.Context(upNextZone{ID: 1})
	assert.False(t, ok, "an up next entry")

	idle := partOf(t, &playback.State{}, viewmocks.NewMockPlayer(t))
	_, _, ok = idle.Context(trackZone{})
	assert.False(t, ok, "nothing playing")
}

// TestMarkSpan covers a zone cut to the panel, and one with no room marking nothing.
func TestMarkSpan(t *testing.T) {
	t.Parallel()

	cv := canvas.New(20, 3, designtest.Palette(t).Base)
	inside := layout.Rect{Col: 1, Row: 0, Width: 12, Height: 2}

	markSpan(cv, &inside, 4, 0, 30, scrobbleZone{})
	markSpan(cv, &inside, 0, 1, 3, scrobbleZone{})
	markSpan(cv, &inside, 4, 2, 3, scrobbleZone{})

	zones := cv.Zones()
	require.Len(t, zones, 1, "left of the panel and below it mark nothing")
	assert.Equal(t, inside.Col+inside.Width-endInset-4, zones[0].Cells.Width, "cut before the panel's end")
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the current track's title,
// or none with nothing playing.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	assert.Equal(t, trackZone{}, partOf(t, &st, viewmocks.NewMockPlayer(t)).CursorZone())
	assert.Nil(t, partOf(t, &playback.State{}, viewmocks.NewMockPlayer(t)).CursorZone())
}
