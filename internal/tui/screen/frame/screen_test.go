// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"slices"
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
	"github.com/nicholas-fedor/gofi/internal/tui/player/full"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// screenOf returns a screen that shows a playback state with the up next cursor on an entry, and an
// empty main panel.
//
// Parameters:
//   - st: the playback state.
//   - cursor: the index of the entry under the up next cursor.
//
// Returns:
//   - *Values: the screen.
func screenOf(st *playback.State, cursor int) *Values {
	return &Values{
		Main: func(*canvas.Canvas, *layout.Rect, *style.Palette) {}, Dialogs: nil,
		Header: header.Values{Crumbs: []string{"Albums"}, Note: nil, Box: header.Box{}},
		Toasts: &toast.Stack{}, Help: nil, Tabs: nil,
		Sidebar: sidebar.Values{Views: nil, Sources: nil, Cursor: -1, Open: 0, Active: -1, Settings: false, Empty: false},
		Playing: player.Playing{
			State: st, Icons: nil, Cover: nil, Source: player.SourceName{Name: "", Mark: "", Tone: ""}, Mark: "",
			Cursor: cursor,
		},
		UpNext: upnext.Look{Cursor: -1}, Open: 0, Focused: true,
	}
}

// shown draws a frame of a size that shows a playback state with the up next cursor on an entry,
// and returns the canvas.
//
// Parameters:
//   - t: the test.
//   - width: the frame's width in cells.
//   - height: the frame's height in cells.
//   - st: the playback state.
//   - cursor: the index of the entry under the up next cursor.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func shown(t *testing.T, width, height int, st *playback.State, cursor int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)

	Draw(cv, screenOf(st, cursor), pal)

	return cv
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

// TestDrawFull covers the full layout's regions around the main panel. At 120x36, those are the
// header, the sidebar, and the Now playing panel with the current track's source. From 200x50, the
// Up next panel and the track's format after its source join them.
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
	screen.Playing.Source = player.SourceName{Name: "Navidrome", Mark: style.GlyphStatus, Tone: theme.Success}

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

// TestDrawOverlays covers what shows over the compact and full layouts, which are the dialogs, the
// toasts over the main panel and the dialogs, and the help overlay.
//
// The toast's zone lies over the dialog's zone. The help overlay's close zone covers the whole
// window, and a click anywhere closes it. The main panel draws without the focus colors while
// another panel has focus.
func TestDrawOverlays(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	screen := screenOf(&st, 0)
	screen.Focused = false
	screen.Toasts.Push(ask.Info, "Saved theme Dusk", "")
	screen.Main = func(_ *canvas.Canvas, _ *layout.Rect, pal *style.Palette) {
		assert.True(t, pal.Blurred, "another panel has focus")
	}

	// The dialog covers the whole window and marks it as its own.
	dialogs := 0
	screen.Dialogs = func(cv *canvas.Canvas, pal *style.Palette) {
		dialogs++

		cv.Fill(0, 0, cv.Width(), cv.Height(), pal.Base)
		cv.Mark(0, 0, cv.Width(), cv.Height(), "dialog")
	}

	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)
	Draw(cv, screen, pal)

	rows := strings.Split(cv.Plain(), "\n")
	row := slices.IndexFunc(rows, func(line string) bool { return strings.Contains(line, "Saved theme Dusk") })
	require.GreaterOrEqual(t, row, 0, "the toast shows over the dialog")
	assert.Equal(t, 1, dialogs)

	col := canvas.Width(rows[row][:strings.Index(rows[row], "Saved theme Dusk")])
	zone, ok := cv.Zones().At(col, row)
	assert.True(t, ok)
	assert.Equal(t, toast.Zone{Index: 0}, zone.Tag, "a click on the toast reaches it")

	screen.Help = []keymap.Group{{Title: "Playback", Entries: nil}}
	cv = canvas.New(120, 36, pal.Base)
	Draw(cv, screen, pal)

	zone, ok = cv.Zones().At(60, 18)
	assert.True(t, ok)
	assert.Equal(t, help.CloseZone{}, zone.Tag)
}

// TestDrawCompact covers the compact layout. The header and the tab strip with the open tab are at
// the top, the main panel is below them, and the player is at the bottom.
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

// TestQueueZones covers the zones of the queue rows where a frame places them.
//
// That is a row of the mini player's up next list across the whole 44x14 window, and an entry of
// the Up next panel at 200x50 with how many entries the panel shows.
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
			want: canvas.Zone{Tag: upnext.RowZone{Index: 2}, Cells: layout.Rect{Col: 0, Row: 4, Width: 44, Height: 1}, Hover: true},
		},
		{
			name: "an Up next panel entry", width: 200, height: 50, col: 161, row: 8,
			want: canvas.Zone{
				Tag: upnext.PanelZone{ID: 7, Rows: 41}, Cells: layout.Rect{Col: 161, Row: 8, Width: 37, Height: 1}, Hover: true,
			},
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

// TestCursorRowUsesSelectionColors covers the up next row under the cursor getting the
// selection background and the other rows not.
func TestCursorRowUsesSelectionColors(t *testing.T) {
	t.Parallel()

	st := designtest.State()

	out := shown(t, 37, 12, &st, 1).Render()
	rows := strings.Split(out, "\n")

	assert.Contains(t, rows[3], "48;2;31;74;83", "the second up next row is the cursor row")
	assert.NotContains(t, rows[2], "48;2;31;74;83")
}

// TestMiniQueueRow covers the mini layout keeping one queue row above the boxed player of a 44x10
// window.
func TestMiniQueueRow(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	rows := strings.Split(shown(t, 44, 10, &st, 0).Plain(), "\n")

	assert.Equal(t, "   1 Man Next Door                    5:55  ", rows[1])
}

// TestArt covers the art tiles a frame shows:
//   - in the full layout, the main panel's, and the current entry's cover at the Now playing
//     panel's size or the art its stream names.
//   - in the compact layout, the main panel's alone.
//   - in a mini layout, none.
func TestArt(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	item, ok := st.NowPlaying()
	require.True(t, ok)

	var asked layout.Rect

	panel := func(area layout.Rect) []artwork.Want {
		asked = area

		return []artwork.Want{{Source: "local", Album: "mezzanine", BG: theme.Background, Size: full.PlayerTile()}}
	}

	wanted := wantedArt(120, 36, &st, panel)
	require.Len(t, wanted, 2)
	assert.Equal(t, artwork.Want{Source: item.Source, Album: item.AlbumRef, BG: theme.Surface, Size: full.PlayerTile()},
		wanted[0])
	assert.Equal(t, layout.MainPanel(120, 36), asked)

	assert.Equal(t, artwork.Want{BG: theme.Surface, Size: full.PlayerTile()},
		wantedArt(120, 36, &playback.State{}, panel)[0], "nothing plays, which shows the note")

	onAir := st
	onAir.StreamArt = "https://x.example/mezzanine.jpg"

	assert.Equal(t, artwork.Want{
		Source: item.Source, Album: "https://x.example/mezzanine.jpg", BG: theme.Surface, Size: full.PlayerTile(),
	}, wantedArt(120, 36, &onAir, panel)[0], "a stream's art takes the cover's place")

	compact := wantedArt(80, 24, &st, panel)
	assert.Equal(t, []artwork.Want{{Source: "local", Album: "mezzanine", BG: theme.Background, Size: full.PlayerTile()}},
		compact, "the compact layout's player draws no cover")
	assert.Equal(t, layout.MainPanel(80, 24), asked)

	assert.Nil(t, wantedArt(60, 12, &st, panel), "a mini layout draws no cover")
}
