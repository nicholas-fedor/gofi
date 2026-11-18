// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
)

// screenOf returns a screen that shows a playback state with the up next cursor on an entry, and
// an empty main panel.
func screenOf(st *playback.State, cursor int) *Screen {
	return &Screen{
		Main: func(*canvas.Canvas, *layout.Rect, *style.Palette) {}, Dialogs: nil, Box: header.Box{},
		Toasts: &toast.Stack{}, Help: nil, Crumbs: []string{"Albums"}, Tabs: nil,
		Sidebar: sidebar.Values{Views: nil, Sources: nil, Cursor: -1, Open: 0, Active: -1, Settings: false, Empty: false},
		Playing: Playing{
			State: st, Icons: nil, Cover: nil, Source: SourceName{Name: "", Mark: "", Tone: ""}, Mark: "", Cursor: cursor,
		},
		UpNext: player.UpNextLook{Scroll: player.UpNextScroll{}, Cursor: -1}, Open: 0, Focused: true,
	}
}

// shown draws a frame of a size that shows a playback state with the up next cursor on an entry,
// and returns the canvas.
func shown(t *testing.T, width, height int, st *playback.State, cursor int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)

	Draw(cv, screenOf(st, cursor), pal)

	return cv
}

// shownRows returns the rows of a frame of a size that shows a playback state, as plain text.
func shownRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	return strings.Split(shown(t, width, height, st, 0).Plain(), "\n")
}

// TestTooSmall covers sizes below the smallest player drawing the too small notice, and 30x5
// drawing the player.
func TestTooSmall(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	for _, size := range [][2]int{{29, 24}, {80, 4}, {10, 2}} {
		got := shown(t, size[0], size[1], &st, 0).Plain()
		assert.True(t, strings.HasPrefix(got, " gofi"), "%v", size)
	}

	got := shown(t, 30, 5, &st, 0).Plain()
	assert.Contains(t, got, "Dissolved Girl", "30x5 is the smallest player")
}

// TestDrawFull covers the full layout's chrome around the main panel: the header, the sidebar and
// the Now playing panel with the current track's source at 120x36, and from 200x50 the Up next
// panel and the track's format after its source.
func TestDrawFull(t *testing.T) {
	t.Parallel()

	st := designtest.HistoryState()
	for i := range st.Queue {
		st.Queue[i].Item.Format = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 900}
	}

	screen := screenOf(&st, 0)
	screen.Sidebar = sidebar.Values{
		Views:   []sidebar.View{{Icon: style.IconAlbums, Title: "Albums", Note: "", Number: 2, Header: false}},
		Sources: nil, Cursor: -1, Open: 2, Active: -1, Settings: false, Empty: false,
	}
	screen.Playing.Source = SourceName{Name: "Navidrome", Mark: style.GlyphStatus, Tone: theme.Success}

	var drewMain layout.Rect

	screen.Main = func(_ *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
		drewMain = *area

		assert.False(t, pal.Blurred, "the main panel has focus")
	}

	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)
	Draw(cv, screen, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[0], "gofi › Albums")
	assert.Equal(t, "╭─ Library ────────────╮", string([]rune(rows[1])[:24]))
	assert.Equal(t, "│▎ ◉ Albums          2 │", string([]rune(rows[2])[:24]))
	assert.Equal(t, layout.MainPanel(120, 36), drewMain)
	assert.True(t, strings.HasPrefix(rows[30], "╭─ Now playing ─"))
	assert.Contains(t, rows[33], style.GlyphStatus+" Navidrome")
	assert.NotContains(t, rows[33], "FLAC", "a window without the Up next panel leaves the format out")

	wide := canvas.New(200, 50, pal.Base)
	Draw(wide, screen, pal)

	wideRows := strings.Split(wide.Plain(), "\n")
	assert.Contains(t, wideRows[1], "Up next")
	assert.Contains(t, wideRows[47], "Navidrome  FLAC · 16-bit · 44.1 kHz")
}

// TestDrawOverlays covers what shows over the compact and full layouts: the toasts over the main
// panel, the dialogs, and the help overlay, which covers every zone so a click anywhere closes it.
// The main panel draws without the focus colors while another panel has focus.
func TestDrawOverlays(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	screen := screenOf(&st, 0)
	screen.Focused = false
	screen.Toasts.Push(ask.Info, "Saved theme Dusk", "")
	screen.Main = func(_ *canvas.Canvas, _ *layout.Rect, pal *style.Palette) {
		assert.True(t, pal.Blurred, "another panel has focus")
	}

	dialogs := 0
	screen.Dialogs = func(*canvas.Canvas, *style.Palette) { dialogs++ }
	screen.Help = []keymap.Group{{Title: "Playback", Entries: nil}}

	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)
	Draw(cv, screen, pal)

	assert.Contains(t, cv.Plain(), "Saved theme Dusk")
	assert.Equal(t, 1, dialogs)

	zone, ok := cv.Zones().At(60, 18)
	assert.True(t, ok)
	assert.Equal(t, help.CloseZone{}, zone.Tag)
}

// TestDrawCompact covers the compact layout: the header and the tab strip with the open tab, the
// main panel below them and the player at the bottom.
func TestDrawCompact(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	screen := screenOf(&st, 0)
	screen.Tabs = []tabstrip.Tab{{Title: "Artists", Number: 1}, {Title: "Albums", Number: 2}}
	screen.Open = 2

	rows := strings.Split(func() string {
		pal := designtest.Palette(t)
		cv := canvas.New(80, 24, pal.Base)
		Draw(cv, screen, pal)

		return cv.Plain()
	}(), "\n")

	assert.Contains(t, rows[0], "gofi › Albums")
	assert.True(t, strings.HasPrefix(rows[1], "   1 Artists  2 Albums "))
	assert.True(t, strings.HasPrefix(rows[19], "── Now playing"))
}

// TestQueueZones covers the zones of the queue rows where a frame places them: a row of the mini
// player's up next list across the whole 44x14 window, and an entry of the Up next panel at
// 200x50 with how many entries the panel shows.
func TestQueueZones(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	// tests lists a window size with a cell of a queue row and the zone that holds it.
	tests := []struct {
		name          string
		width, height int
		col, row      int
		want          canvas.Zone
	}{
		{
			name: "a mini up next row", width: 44, height: 14, col: 0, row: 4,
			want: canvas.Zone{Tag: player.UpNextRowZone{Index: 2}, Col: 0, Row: 4, Width: 44, Height: 1},
		},
		{
			name: "an Up next panel entry", width: 200, height: 50, col: 161, row: 8,
			want: canvas.Zone{Tag: player.UpNextPanelZone{ID: 7, Rows: 41}, Col: 161, Row: 8, Width: 38, Height: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			zone, found := shown(t, tt.width, tt.height, &st, 0).Zones().At(tt.col, tt.row)
			require.True(t, found)
			assert.Equal(t, tt.want, zone)
		})
	}
}

// TestTrackFormat covers the format the Now playing panel names after the source: the codec, the
// bit depth and the sample rate without the bitrate, none for a station or another live stream,
// and none without a current track.
func TestTrackFormat(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	st.Queue[0].Item.Format = audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2400}
	assert.Equal(t, "FLAC · 24-bit · 96 kHz", trackFormat(&st))

	live := st
	live.Stream = audio.Live{Name: "FIP", Genre: "", Description: "", Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 48000, Bitrate: 128}, Variable: false}
	assert.Empty(t, trackFormat(&live))

	assert.Empty(t, trackFormat(&playback.State{}))
}

// TestArt covers the art tiles a frame shows: in the full layout the current entry's cover at
// the Now playing panel's size and the main panel's, and none in a smaller one.
func TestArt(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	item, ok := st.NowPlaying()
	require.True(t, ok)

	var asked layout.Rect

	panel := func(area layout.Rect) []artwork.Want {
		asked = area

		return []artwork.Want{{Source: "local", Album: "mezzanine", BG: theme.Background, Size: PlayerTile()}}
	}

	wanted := Art(120, 36, &st, panel)
	require.Len(t, wanted, 2)
	assert.Equal(t, artwork.Want{Source: item.Source, Album: item.AlbumRef, BG: theme.Surface, Size: PlayerTile()},
		wanted[0])
	assert.Equal(t, layout.MainPanel(120, 36), asked)

	assert.Len(t, Art(120, 36, &playback.State{}, panel), 1, "nothing plays")
	assert.Nil(t, Art(80, 24, &st, panel), "the compact layout draws no cover")
}
