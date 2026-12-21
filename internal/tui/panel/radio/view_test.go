// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// drawnRadio draws the Radio panel alone on a canvas of its own size.
//
// Parameters:
//   - t: the test.
//   - width: the panel width.
//   - height: the panel height.
//   - st: the playback state.
//   - s: the Radio view.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawnRadio(t *testing.T, width, height int, st *playback.State, s *State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)

	s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height},
		&view.Frame{Playback: st, Marks: nil, Control: nil, Covers: nil}, pal)

	return cv
}

// TestDrawRadioMatchesBoard covers the Radio panel reproducing the panel region of the 120x36
// Radio board cell for cell.
func TestDrawRadioMatchesBoard(t *testing.T) {
	t.Parallel()

	st := radio.Playback()
	s := boardView(t, &st)
	area := radio.Panel()

	got := strings.Split(drawnRadio(t, area.Width, area.Height, &st, s).Plain(), "\n")

	assert.Equal(t, designtest.Region(t, radio.RadioBoard, &area), got)
}

// TestDrawRadioStyles covers the colors of the Radio board:
//   - the focused title and the buttons.
//   - the playing and cursor rows.
//   - the dimmer columns and the decoders the board shows.
//   - the NOW STREAMING block.
func TestDrawRadioStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := radio.Playback()
	s := boardView(t, &st)
	area := radio.Panel()
	rows := strings.Split(drawnRadio(t, area.Width, area.Height, &st, s).Render(), "\n")

	// tests lists a piece of text, the row it is on, and the style it starts with.
	tests := []struct {
		name  string
		text  string
		style canvas.Style
		row   int
	}{
		{"title", "Radio", pal.Style(theme.Accent, theme.Background, true), 0},
		{"count", "9 stations", pal.Style(theme.TextDim, theme.Background, false), 0},
		{"add", addButton, pal.Style(theme.AccentFg, theme.Accent, true), 0},
		{"import", importButton, pal.Style(theme.Text, theme.SurfaceAlt, false), 0},
		{"browse", browseButton, pal.Style(theme.Text, theme.SurfaceAlt, false), 0},
		{"header", "Station", pal.Style(theme.TextMuted, theme.Background, true), 1},
		{"marker", style.GlyphPlaying, pal.Style(theme.Playing, theme.Background, false), 10},
		{"playing name", "SomaFM · Groove", pal.Style(theme.Playing, theme.Background, true), 10},
		{"genre", "Ambient / downtempo", pal.Style(theme.TextMuted, theme.Background, false), 10},
		{"country", "US", pal.Style(theme.TextDim, theme.Background, false), 10},
		{"native", "✓ native", pal.Style(theme.Success, theme.Background, false), 10},
		{"plain name", "Radio Paradise", pal.Style(theme.Text, theme.Background, false), 8},
		{"cursor name", "NTS Radio 1", pal.CursorBold, 7},
		{"cursor decoder", "▸ ffmpeg", pal.Cursor, 7},
		{"ffmpeg", "▸ ffmpeg", pal.Style(theme.Warning, theme.Background, false), 6},
		{"label", streamLabel, pal.Style(theme.TextDim, theme.Background, true), 14},
		{"stream title", radio.RadioOnAir, pal.Style(theme.Text, theme.Background, true), 15},
		{"station line", "SomaFM · Groove Salad · MP3", pal.Style(theme.TextMuted, theme.Background, false), 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestDrawRadioNeedsFFmpeg covers the decoder cell of an AAC station on a computer without ffmpeg,
// which reads × needs ffmpeg in the error color.
func TestDrawRadioNeedsFFmpeg(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := radio.Playback()
	at := &clock{at: radio.Epoch()}
	lineup := &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}
	s := New(runtimeOf(t, &fakePlayer{}, at.now, lineup), &Deps{
		Stations: boardLibrary(t), Favorites: nil, Directory: nil, Noter: nil, Adder: nil,
		Decoder: func(codec string) ffmpeg.Support { return ffmpeg.SupportFor(codec, nil) },
	})

	area := radio.Panel()
	s.Resize(area)
	loaded(t, s, s.list())
	s.observe(&st)

	cv := drawnRadio(t, area.Width, area.Height, &st, s)
	plain := strings.Split(cv.Plain(), "\n")
	rows := strings.Split(cv.Render(), "\n")

	// KEXP 90.3 streams AAC on the fourth row, away from the cursor on the first.
	const kexpRow = 6

	assert.Contains(t, plain[kexpRow], "KEXP 90.3")
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Error, theme.Background, false)),
		designtest.StyleAt(t, rows[kexpRow], "× needs ffmpeg"))
}

// TestDrawRadioStates covers the panel:
//   - before the stations arrive.
//   - after they fail to load.
//   - with a station whose details are unknown streaming without a title.
//   - in panels too narrow for every button.
func TestDrawRadioStates(t *testing.T) {
	t.Parallel()

	at := &clock{at: radio.Epoch()}
	idle := playback.State{}
	width := radio.Panel().Width

	// newView returns a Radio view with nothing loaded.
	newView := func() *State {
		return newEmpty(t, at.now)
	}

	blank := "│" + strings.Repeat(" ", width-2) + "│"

	loading := strings.Split(drawnRadio(t, width, 10, &idle, newView()).Plain(), "\n")
	assert.True(t, strings.HasPrefix(loading[0], "╭─ Radio ───"), "no count shows before the stations arrive")
	assert.Equal(t, blank, loading[3], "no rows show")

	failed := newView()
	failed.land(&stationsMsg{err: errRadio, stations: nil})

	failedRows := strings.Split(drawnRadio(t, width, 10, &idle, failed).Plain(), "\n")
	assert.True(t, strings.HasPrefix(failedRows[3], "│  × load failed · ctrl+r "), failedRows[3])

	low := drawnRadio(t, width, style.BorderCells+table.HeaderRows, &idle, failed).Plain()
	assert.NotContains(t, low, "load failed", "a panel with no room for rows shows no failure row")

	unknown := newView()
	unknown.land(&stationsMsg{err: nil, stations: []listedStation{{
		Name: "Groove Salad", URL: radio.RadioStream, Genre: "", Codec: "", Country: "", Kbps: 0,
		Decoder: ffmpeg.SupportUnknown, Variable: false,
	}}})

	st := radio.Playback()
	st.StreamTitle = ""
	st.Queue[0].Item.Title = "Groove Salad"
	unknown.observe(&st)

	rows := strings.Split(drawnRadio(t, width, 12, &st, unknown).Plain(), "\n")
	assert.Equal(t, "│▶ Groove Salad"+strings.Repeat(" ", width-16)+"│", rows[3], "unknown details stay blank")
	assert.Equal(t, "│ "+streamLabel+strings.Repeat(" ", width-16)+"│", rows[6])
	assert.Equal(t, blank, rows[7], "no title is on air yet")
	assert.Equal(t, "│ Groove Salad"+strings.Repeat(" ", width-15)+"│", rows[8], "only the station is known")

	cramped := style.BorderCells + table.HeaderRows + streamGap + streamRows - 1
	squeezed := drawnRadio(t, width, cramped, &st, unknown).Plain()
	assert.NotContains(t, squeezed, streamLabel, "a panel too low for the block shows only the list")
	assert.Contains(t, squeezed, "▶ Groove Salad")

	narrow := strings.Split(drawnRadio(t, 60, 6, &idle, unknown).Plain(), "\n")
	assert.Equal(t, "╭─ Radio 1 station ─────── "+addButton+"─"+importButton+"╮", narrow[0],
		"the last button leaves first")

	tiny := strings.Split(drawnRadio(t, 30, 6, &idle, unknown).Plain(), "\n")
	assert.Equal(t, "╭─ Radio 1 station ──────────╮", tiny[0], "no button fits beside the title")
}

// TestDrawRadioNoStations covers a Radio view whose stations have loaded and hold none, which says
// so on one row in text-dim in place of a blank list.
func TestDrawRadioNoStations(t *testing.T) {
	t.Parallel()

	at := &clock{at: radio.Epoch()}
	idle := playback.State{}
	width := radio.Panel().Width
	view := newEmpty(t, at.now)
	view.land(&stationsMsg{err: nil, stations: nil})

	cv := drawnRadio(t, width, 10, &idle, view)
	rows := strings.Split(cv.Plain(), "\n")

	assert.True(t, strings.HasPrefix(rows[0], "╭─ Radio 0 stations ─"), rows[0])
	assert.True(t, strings.HasPrefix(rows[3], "│  "+noStationsCopy+" "), rows[3])
	assert.Equal(t, designtest.Palette(t).Style(theme.TextDim, theme.Background, false), cv.StyleAt(3, 3), "the row is dim")

	low := drawnRadio(t, width, style.BorderCells+table.HeaderRows, &idle, view).Plain()
	assert.NotContains(t, low, noStationsCopy, "a panel with no room for rows shows no note")
}

// TestDrawRadioStreamReport covers the NOW STREAMING block naming the codec and bitrate the
// stream reported over the station's stored ones. The codec is cased as the boards case codecs.
// A variable bitrate is marked approximate and takes a thousands separator.
func TestDrawRadioStreamReport(t *testing.T) {
	t.Parallel()

	st := radio.Playback()
	s := boardView(t, &st)
	area := radio.Panel()

	st.Stream = audio.Live{
		Name: "", Genre: "", Description: "",
		Format:   audio.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 0, Bitrate: 1411},
		Variable: true, ICY: true,
	}

	rows := strings.Split(drawnRadio(t, area.Width, area.Height, &st, s).Plain(), "\n")
	assert.Contains(t, rows[16], "│ SomaFM · Groove Salad · Vorbis ~1,411 kbps · title updated 0:42 ago ")
}

// TestDrawRadioZones covers the zones the panel marks: each button with its key, under the button's
// text, and each station row with its place in the list.
func TestDrawRadioZones(t *testing.T) {
	t.Parallel()

	st := radio.Playback()
	area := radio.Panel()
	cv := drawnRadio(t, area.Width, area.Height, &st, boardView(t, &st))

	tags := make([]any, 0, len(cv.Zones()))
	for _, zone := range cv.Zones() {
		tags = append(tags, zone.Tag)
	}

	for _, want := range []any{
		buttonZone{Key: keymap.New},
		buttonZone{Key: keymap.Import},
		buttonZone{Key: keymap.Browse},
		rowZone{Index: 0},
		rowZone{Index: len(boardStations()) - 1},
	} {
		assert.Contains(t, tags, want)
	}

	for text, key := range map[string]string{"+ Add station": keymap.New, "Import": keymap.Import, "Browse": keymap.Browse} {
		tag, marked := designtest.ZoneAt(t, cv, text)
		require.True(t, marked, "%s is a zone", text)
		assert.Equal(t, buttonZone{Key: key}, tag, "%s does what its key does", text)
	}

	assert.Empty(t, buttonKey(1), "a rule between the buttons takes no click")
}

// TestDrawRadioBrowse covers the panel showing Browse in the list's place while Browse shows, and
// the list again once it closes.
func TestDrawRadioBrowse(t *testing.T) {
	t.Parallel()

	st := playback.State{}
	s, _, _ := browsingRadio(t)
	area := radio.Panel()

	assert.Contains(t, drawnRadio(t, area.Width, area.Height, &st, s).Plain(), "─ "+browse.Title+" ")

	s.browse.Close()
	assert.Contains(t, drawnRadio(t, area.Width, area.Height, &st, s).Plain(), "─ "+title+" ")
}
