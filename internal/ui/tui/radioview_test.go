// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// radioClock is a clock the tests move by hand.
type radioClock struct {
	// at is the time the clock reads.
	at time.Time
}

// The Radio board's panel and sample, from the 120x36 frame.
const (
	// radioBoardCol is the frame column of the Radio panel's left border.
	radioBoardCol = 24
	// radioBoardRow is the frame row of the Radio panel's top border.
	radioBoardRow = 1
	// radioBoardWidth is the width of the Radio panel, border included.
	radioBoardWidth = 96
	// radioBoardHeight is the height of the Radio panel, border included.
	radioBoardHeight = 29
	// radioBoardURL is the stream of SomaFM Groove Salad, the station the board plays.
	radioBoardURL = "https://ice.somafm.com/groovesalad-128-mp3"
	// radioBoardTitle is what the board's station says is on air.
	radioBoardTitle = "Bonobo - Kerala"
	// radioBoardAge is how long ago the board's stream title changed.
	radioBoardAge = 42 * time.Second
	// radioBoardCursor is the station the board highlights, NTS Radio 1.
	radioBoardCursor = 2
	// radioBoardEntry is the queue entry ID of the board's station.
	radioBoardEntry = 7
)

// now returns the time the clock reads.
//
// Returns:
//   - time.Time: the time.
func (c *radioClock) now() time.Time {
	return c.at
}

// radioEpoch returns the time the tests' clocks start at.
//
// Returns:
//   - time.Time: the evening of 9 October 2026, in UTC.
func radioEpoch() time.Time {
	return time.Date(2026, time.October, 9, 20, 0, 0, 0, time.UTC)
}

// radioBoardStations returns the stations the Radio board lists, in its order.
//
// Returns:
//   - []radioStation: the stations.
func radioBoardStations() []radioStation {
	// station builds one board row.
	station := func(name, genre, codec, country string, kbps int, decoder audio.Decoder) radioStation {
		return radioStation{
			name: name, url: "https://radio.example/" + strings.ReplaceAll(name, " ", "-"), genre: genre,
			codec: codec, country: country, kbps: kbps, decoder: decoder, variable: false,
		}
	}

	all := []radioStation{
		station("SomaFM · Groove Salad", "Ambient / downtempo", "MP3", "US", 128, audio.DecoderNative),
		station("Radio Paradise · Main Mix", "Eclectic", "FLAC", "US", 900, audio.DecoderNative),
		station("NTS Radio 1", "Eclectic", "AAC", "UK", 128, audio.DecoderFFmpeg),
		station("KEXP 90.3", "Indie / alternative", "AAC", "US", 160, audio.DecoderFFmpeg),
		station("FIP", "Jazz / eclectic", "MP3", "FR", 192, audio.DecoderNative),
		station("dublab", "Experimental", "MP3", "US", 128, audio.DecoderNative),
		station("WFMU", "Freeform", "MP3", "US", 128, audio.DecoderNative),
		// The store labels codecs in upper case, and the list cases Vorbis as the board does.
		station("SomaFM · Drone Zone", "Ambient", "VORBIS", "US", 128, audio.DecoderNative),
		station("BBC Radio 6 Music", "Alternative", "HLS/AAC", "UK", 320, audio.DecoderNeedsFFmpeg),
	}

	all[0].url = radioBoardURL
	all[1].variable = true

	return all
}

// radioBoardPlayback returns the playback state the Radio board shows: SomaFM Groove Salad
// streaming with its title on air.
//
// Returns:
//   - playback.State: the state.
func radioBoardPlayback() playback.State {
	return playback.State{
		Err: nil, StreamTitle: radioBoardTitle,
		Queue: []playback.Entry{{Item: playback.Item{
			Source: sources.RadioKey, Ref: radioBoardURL, Title: "SomaFM · Groove Salad", Artist: "", Album: "", Year: 0,
			Duration: 0,
		}, ID: radioBoardEntry}},
		Version: 1, Current: radioBoardEntry, Position: 0, Duration: 0, Volume: 0.72, Status: playback.StatusPlaying,
		Repeat: playback.RepeatOff, Shuffle: false,
	}
}

// radioBoardView returns the Radio view the board shows: the stations loaded, NTS Radio 1 under
// the cursor, and the stream title on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//
// Returns:
//   - *radioState: the view.
func radioBoardView(t *testing.T, st *playback.State) *radioState {
	t.Helper()

	clock := &radioClock{at: radioEpoch()}
	rs := newRadioState(&fakeRadioLister{stations: nil, err: nil}, &fakeRadioPlayer{},
		testRun(t), clock.now)

	rs.resize(radioBoardHeight - style.BorderCells)
	rs.land(&radioStationsMsg{err: nil, stations: radioBoardStations()})
	rs.observe(st)

	clock.at = clock.at.Add(radioBoardAge)
	rs.observe(st)

	for range radioBoardCursor {
		_, handled := rs.key("down")
		require.True(t, handled)
	}

	return rs
}

// testRun returns a runner that runs work at once under the test's context, as a stand-in
// for [Model]'s.
//
// Parameters:
//   - t: the test, whose context the work runs under.
//
// Returns:
//   - runFunc: the runner.
func testRun(t *testing.T) runFunc {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// drawnRadio draws the Radio panel alone on a canvas of its own size.
//
// Parameters:
//   - t: the test.
//   - width: the panel width.
//   - height: the panel height.
//   - st: the playback state.
//   - rs: the Radio view.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawnRadio(t *testing.T, width, height int, st *playback.State, rs *radioState) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)

	drawRadio(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, st, rs, pal)

	return cv
}

// radioBoardRegion returns the Radio panel's rows cut from the 120x36 frame.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the panel's rows.
func radioBoardRegion(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", "radio-120x36.txt"))
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	region := make([]string, 0, radioBoardHeight)

	for _, line := range lines[radioBoardRow : radioBoardRow+radioBoardHeight] {
		runes := []rune(line)
		region = append(region, string(runes[radioBoardCol:radioBoardCol+radioBoardWidth]))
	}

	return region
}

// TestDrawRadioMatchesBoard covers the Radio panel reproducing the panel region of the 120x36
// Radio board cell for cell.
func TestDrawRadioMatchesBoard(t *testing.T) {
	t.Parallel()

	st := radioBoardPlayback()
	rs := radioBoardView(t, &st)

	got := strings.Split(drawnRadio(t, radioBoardWidth, radioBoardHeight, &st, rs).Plain(), "\n")

	assert.Equal(t, radioBoardRegion(t), got)
}

// TestDrawRadioStyles covers the colors of the Radio board: the focused title, the buttons, the
// playing and cursor rows, the dimmer columns, each decoder and the NOW STREAMING block.
func TestDrawRadioStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := radioBoardPlayback()
	rs := radioBoardView(t, &st)
	rows := strings.Split(drawnRadio(t, radioBoardWidth, radioBoardHeight, &st, rs).Render(), "\n")

	// tests lists a piece of text, the row it is on and the style it starts with.
	tests := []struct {
		name  string
		text  string
		style canvas.Style
		row   int
	}{
		{"title", "Radio", pal.Style(theme.Accent, theme.Background, true), 0},
		{"count", "9 stations", pal.Style(theme.TextDim, theme.Background, false), 0},
		{"add", radioAddButton, pal.Style(theme.AccentFg, theme.Accent, true), 0},
		{"import", radioImportButton, pal.Style(theme.Text, theme.SurfaceAlt, false), 0},
		{"browse", radioBrowseButton, pal.Style(theme.Text, theme.SurfaceAlt, false), 0},
		{"header", "Station", pal.Style(theme.TextMuted, theme.Background, true), 1},
		{"marker", style.GlyphPlaying, pal.Style(theme.Playing, theme.Background, false), 3},
		{"playing name", "SomaFM · Groove", pal.Style(theme.Playing, theme.Background, true), 3},
		{"genre", "Ambient / downtempo", pal.Style(theme.TextMuted, theme.Background, false), 3},
		{"country", "US", pal.Style(theme.TextDim, theme.Background, false), 3},
		{"native", "✓ native", pal.Style(theme.Success, theme.Background, false), 3},
		{"plain name", "Radio Paradise", pal.Style(theme.Text, theme.Background, false), 4},
		{"cursor name", "NTS Radio 1", pal.CursorBold, 5},
		{"cursor decoder", "▸ ffmpeg", pal.Cursor, 5},
		{"ffmpeg", "▸ ffmpeg", pal.Style(theme.Warning, theme.Background, false), 6},
		{"needs ffmpeg", "× needs ffmpeg", pal.Style(theme.Error, theme.Background, false), 11},
		{"label", radioStreamLabel, pal.Style(theme.TextDim, theme.Background, true), 14},
		{"stream title", radioBoardTitle, pal.Style(theme.Text, theme.Background, true), 15},
		{"station line", "SomaFM · Groove Salad · MP3", pal.Style(theme.TextMuted, theme.Background, false), 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestDrawRadioStates covers the panel before the stations arrive, after they fail to load,
// with a station whose details are unknown streaming without a title, and in panels too narrow
// for every button.
func TestDrawRadioStates(t *testing.T) {
	t.Parallel()

	clock := &radioClock{at: radioEpoch()}
	idle := playback.State{}

	// newView returns a Radio view with nothing loaded.
	newView := func() *radioState {
		return newRadioState(&fakeRadioLister{stations: nil, err: nil}, &fakeRadioPlayer{}, testRun(t), clock.now)
	}

	blank := "│" + strings.Repeat(" ", radioBoardWidth-2) + "│"

	loading := strings.Split(drawnRadio(t, radioBoardWidth, 10, &idle, newView()).Plain(), "\n")
	assert.True(t, strings.HasPrefix(loading[0], "╭─ Radio ───"), "no count shows before the stations arrive")
	assert.Equal(t, blank, loading[3], "no rows show")

	failed := newView()
	failed.land(&radioStationsMsg{err: errRadio, stations: nil})

	failedRows := strings.Split(drawnRadio(t, radioBoardWidth, 10, &idle, failed).Plain(), "\n")
	assert.True(t, strings.HasPrefix(failedRows[3], "│  × load failed · ctrl+r "), failedRows[3])

	low := drawnRadio(t, radioBoardWidth, style.BorderCells+table.HeaderRows, &idle, failed).Plain()
	assert.NotContains(t, low, "load failed", "a panel with no room for rows shows no failure row")

	unknown := newView()
	unknown.land(&radioStationsMsg{err: nil, stations: []radioStation{{
		name: "Groove Salad", url: radioBoardURL, genre: "", codec: "", country: "", kbps: 0,
		decoder: audio.DecoderUnknown, variable: false,
	}}})

	st := radioBoardPlayback()
	st.StreamTitle = ""
	st.Queue[0].Item.Title = "Groove Salad"
	unknown.observe(&st)

	rows := strings.Split(drawnRadio(t, radioBoardWidth, 12, &st, unknown).Plain(), "\n")
	assert.Equal(t, "│▶ Groove Salad"+strings.Repeat(" ", radioBoardWidth-16)+"│", rows[3], "unknown details stay blank")
	assert.Equal(t, "│ "+radioStreamLabel+strings.Repeat(" ", radioBoardWidth-16)+"│", rows[6])
	assert.Equal(t, blank, rows[7], "no title is on air yet")
	assert.Equal(t, "│ Groove Salad"+strings.Repeat(" ", radioBoardWidth-15)+"│", rows[8], "only the station is known")

	cramped := style.BorderCells + table.HeaderRows + radioStreamGap + radioStreamRows - 1
	squeezed := drawnRadio(t, radioBoardWidth, cramped, &st, unknown).Plain()
	assert.NotContains(t, squeezed, radioStreamLabel, "a panel too low for the block shows only the list")
	assert.Contains(t, squeezed, "▶ Groove Salad")

	narrow := strings.Split(drawnRadio(t, 60, 6, &idle, unknown).Plain(), "\n")
	assert.Equal(t, "╭─ Radio 1 station ─────── "+radioAddButton+"─"+radioImportButton+"╮", narrow[0],
		"the last button leaves first")

	tiny := strings.Split(drawnRadio(t, 30, 6, &idle, unknown).Plain(), "\n")
	assert.Equal(t, "╭─ Radio 1 station ──────────╮", tiny[0], "no button fits beside the title")
}

// TestDrawRadioNoStations covers a Radio view whose stations have loaded and hold none: one row
// in text-dim says so, in place of a blank list.
func TestDrawRadioNoStations(t *testing.T) {
	t.Parallel()

	clock := &radioClock{at: radioEpoch()}
	idle := playback.State{}
	view := newRadioState(&fakeRadioLister{stations: nil, err: nil}, &fakeRadioPlayer{}, testRun(t), clock.now)
	view.land(&radioStationsMsg{err: nil, stations: nil})

	cv := drawnRadio(t, radioBoardWidth, 10, &idle, view)
	rows := strings.Split(cv.Plain(), "\n")

	assert.True(t, strings.HasPrefix(rows[0], "╭─ Radio 0 stations ─"), rows[0])
	assert.True(t, strings.HasPrefix(rows[3], "│  "+noStationsCopy+" "), rows[3])
	assert.Equal(t, designtest.Palette(t).Style(theme.TextDim, theme.Background, false), cv.StyleAt(3, 3), "the row is dim")

	low := drawnRadio(t, radioBoardWidth, style.BorderCells+table.HeaderRows, &idle, view).Plain()
	assert.NotContains(t, low, noStationsCopy, "a panel with no room for rows shows no note")
}

// TestDrawRadioStreamReport covers the NOW STREAMING block naming the codec and bitrate the
// stream reported over the station's stored ones, cased as the boards case codecs, with a
// variable bitrate marked approximate and a thousands separator.
func TestDrawRadioStreamReport(t *testing.T) {
	t.Parallel()

	st := radioBoardPlayback()
	rs := radioBoardView(t, &st)

	st.Stream = playback.Stream{
		Name: "", Genre: "", Description: "",
		Format:   playback.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 0, Bitrate: 1411},
		Variable: true, ICY: true,
	}

	rows := strings.Split(drawnRadio(t, radioBoardWidth, radioBoardHeight, &st, rs).Plain(), "\n")
	assert.Contains(t, rows[16], "│ SomaFM · Groove Salad · Vorbis ~1,411 kbps · title updated 0:42 ago ")
}
