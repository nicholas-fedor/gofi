// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// beside is the scrobbler's report and the audio output, which the view reads beside the current
// track in the tests.
type beside struct {
	// report is the scrobbler's latest report.
	report *scrobble.Report
	// device is what the audio device plays through.
	device output.Device
}

// Now playing board geometry, that of the main panel of the full layout at 120x36.
const (
	// nowViewBoardWidth is the width of the board's main panel.
	nowViewBoardWidth = 96
	// nowViewBoardHeight is the height of the board's main panel.
	nowViewBoardHeight = 29
	// nowViewBoardCol is the column of the board's main panel, right of the 24-cell sidebar.
	nowViewBoardCol = 24
	// nowViewBoardRow is the row of the board's main panel, below the header.
	nowViewBoardRow = 1
	// nowViewTextCol is the column of the track info in the board's main panel.
	nowViewTextCol = 39
	// lastfmName names Last.fm.
	lastfmName = "Last.fm"
	// listenBrainzName names ListenBrainz.
	listenBrainzName = "ListenBrainz"
)

// serviceName names a scrobbling service as the caller does.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - string: its name.
func serviceName(service string) string {
	if service == scrobble.Lastfm {
		return lastfmName
	}

	return listenBrainzName
}

// boardSource names a source as the board's sidebar names it, for the caller to name the current
// track's source. A server it lists shows with the server's host, and any other source by its kind.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: its name.
func boardSource(key string) string {
	switch key {
	case designtest.ServerKey:
		return "Navidrome · music.home.lan"
	case "radio":
		return "Internet radio"
	case "jellyfin:9":
		return "Jellyfin"
	default:
		return ""
	}
}

// nowViewFrom returns the audio output and the scrobbler's report, which the view reads beside the
// current track. A nil report reads as a report of nothing linked.
//
// Parameters:
//   - device: the audio output.
//   - report: the scrobbler's report, or nil.
//
// Returns:
//   - *beside: both of them.
func nowViewFrom(device output.Device, report *scrobble.Report) *beside {
	if report == nil {
		report = &scrobble.Report{Stream: "", Services: nil, Entry: 0}
	}

	return &beside{report: report, device: device}
}

// nowViewCanvasFrom draws the view alone on a canvas the size of its panel, with the panel at the
// canvas's origin, reading from beside the current track. The current track's source is named as
// the board's sidebar names it.
//
// Parameters:
//   - t: the test.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//   - st: the playback state.
//   - from: the audio output and the scrobbler's report.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func nowViewCanvasFrom(t *testing.T, width, height int, st *playback.State, from *beside) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)
	item, _ := st.NowPlaying()
	view := State{rt: nil, deps: Deps{}, Output: from.device, shown: true}
	look := extras{Cover: nil, Scrobble: from.report, ServiceName: serviceName, Source: boardSource(item.Source)}

	draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, st, &view, &look, pal)

	return cv
}

// nowViewCanvas draws the view alone on a canvas the size of its panel, with the panel at the
// canvas's origin. It uses the board's sources in the sidebar and the board's audio output. The
// play is sent to Last.fm and ListenBrainz.
//
// Parameters:
//   - t: the test.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//   - st: the playback state.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func nowViewCanvas(t *testing.T, width, height int, st *playback.State) *canvas.Canvas {
	t.Helper()

	return nowViewCanvasFrom(t, width, height, st, nowViewFrom(designtest.NowPlayingOutput, designtest.ScrobbleReport(st, scrobble.PlaySent, scrobble.PlaySent)))
}

// nowViewCanvasOn draws the view alone on a canvas the size of its panel, with the panel at the
// canvas's origin and the board's sources in the sidebar. It shows device in place of the board's
// audio output, with no scrobbling service linked.
//
// Parameters:
//   - t: the test.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//   - st: the playback state.
//   - device: the audio output.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func nowViewCanvasOn(t *testing.T, width, height int, st *playback.State, device output.Device) *canvas.Canvas {
	t.Helper()

	return nowViewCanvasFrom(t, width, height, st, nowViewFrom(device, nil))
}

// nowViewRows draws the view alone on a canvas the size of its panel, with the board's sources and
// audio output, and returns its plain rows. The play is sent to Last.fm and ListenBrainz.
//
// Parameters:
//   - t: the test.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//   - st: the playback state.
//
// Returns:
//   - []string: the rows.
func nowViewRows(t *testing.T, width, height int, st *playback.State) []string {
	t.Helper()

	return strings.Split(nowViewCanvas(t, width, height, st).Plain(), "\n")
}

// nowViewBoard returns the main panel of the now playing board. Those are its rows below the header
// and above the Now playing panel, from the column right of the sidebar.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the rows.
func nowViewBoard(t *testing.T) []string {
	t.Helper()

	return designtest.Region(t, "now-playing-120x36.txt", &layout.Rect{
		Col: nowViewBoardCol, Row: nowViewBoardRow, Width: nowViewBoardWidth, Height: nowViewBoardHeight,
	})
}

// nowViewWords returns the words of a plain row from the info column to the right border, one space
// apart. A check can then compare a row's text without its exact spacing.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - string: the words.
func nowViewWords(row string) string {
	runes := []rune(row)

	return strings.Join(strings.Fields(string(runes[nowViewTextCol:len(runes)-1])), " ")
}

// TestNowPlayingViewBoard covers the view against the main panel of the 120x36 board, cell for
// cell:
//   - the track's place on its album.
//   - the format row with its bitrate.
//   - the album gain with its peak.
//   - the source with the server's host.
//   - the audio output.
//   - the play sent to Last.fm and ListenBrainz.
func TestNowPlayingViewBoard(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()

	assert.Equal(t, nowViewBoard(t), nowViewRows(t, nowViewBoardWidth, nowViewBoardHeight, &st))
}

// TestNowPlayingViewColors covers the styles of the 120x36 board:
//   - the focused border with the title in the accent.
//   - the bold title.
//   - the artist in the accent.
//   - the muted album with the track's place.
//   - the dim labels and muted values.
//   - the dim bold up next header.
//   - the entry that plays next in bold, with the later ones muted and the lengths dim.
func TestNowPlayingViewColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()
	rows := strings.Split(nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Render(), "\n")
	on := func(fg theme.Token, bold bool) string {
		return designtest.StyleCode(t, pal.Style(fg, theme.Background, bold))
	}

	assert.Equal(t, on(theme.Accent, true), designtest.StyleAt(t, rows[0], "Now playing"))
	assert.Contains(t, rows[1], designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false))+"│", "the focused border")

	// wants lists text on a row with the style it is drawn in.
	wants := []struct {
		text  string
		style string
		row   int
	}{
		{row: 3, text: "Dissolved Girl", style: on(theme.Text, true)},
		{row: 4, text: "Massive Attack", style: on(theme.Accent, false)},
		{row: 5, text: "Mezzanine · 1998 · track 6 of 11", style: on(theme.TextMuted, false)},
		{row: 7, text: "Format", style: on(theme.TextDim, false)},
		{row: 7, text: "FLAC · 16-bit · 44.1 kHz", style: on(theme.TextMuted, false)},
		{row: 8, text: "ReplayGain", style: on(theme.TextDim, false)},
		{row: 8, text: "album  −7.1 dB  (peak 0.98)", style: on(theme.TextMuted, false)},
		{row: 9, text: "Source", style: on(theme.TextDim, false)},
		{row: 9, text: "Navidrome · music.home.lan", style: on(theme.TextMuted, false)},
		{row: 10, text: "Output", style: on(theme.TextDim, false)},
		{row: 10, text: "ALSA default · 44.1 kHz · float32", style: on(theme.TextMuted, false)},
		{row: 14, text: "UP NEXT", style: on(theme.TextDim, true)},
		{row: 15, text: "Man Next Door", style: on(theme.Text, true)},
		{row: 15, text: "5:55", style: on(theme.TextDim, false)},
		{row: 16, text: "Black Milk", style: on(theme.TextMuted, false)},
	}

	for _, want := range wants {
		assert.Equal(t, want.style, designtest.StyleAt(t, rows[want.row], want.text), "%q on row %d", want.text, want.row)
	}
}

// TestNowPlayingViewStates covers the states the board does not show:
//   - idle with an empty queue or a queue not started.
//   - a radio station.
//   - a source the sidebar does not list.
//   - a track without a format.
//   - a track on an album of several discs.
//   - an output that does not report its backend.
//   - no output.
//   - the last entry.
//   - a short up next list.
//   - long titles cut before the panel's end.
//
// TestTrackPlace and TestGainText cover the other texts of the rows, and TestNowPlayingViewGain the
// ReplayGain row's.
func TestNowPlayingViewStates(t *testing.T) {
	t.Parallel()

	queued := designtest.State()
	queued.Current, queued.Status = 0, playback.StatusStopped

	radio := playback.State{
		Queue:       []queue.Entry{{ID: 1, Item: queue.Item{Source: "radio", Title: "Groove Salad"}}},
		Current:     1,
		StreamTitle: "Boards of Canada - Roygbiv",
		Volume:      1,
		Status:      playback.StatusPlaying,
	}

	unknown := designtest.NowPlayingState()
	unknown.Queue[5].Item.Source = "jellyfin:9"
	unknown.Queue[5].Item.Format = audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0}

	bare := designtest.NowPlayingState()
	bare.Queue[5].Item.Format = audio.Format{Codec: "", BitDepth: 0, SampleRate: 0}

	discs := designtest.NowPlayingState()
	discs.Queue[5].Item.Disc, discs.Queue[5].Item.Number, discs.Queue[5].Item.TrackCount = 2, 3, 9

	last := designtest.NowPlayingState()
	last.Current = last.Queue[len(last.Queue)-1].ID

	short := designtest.NowPlayingState()
	short.Current = short.Queue[len(short.Queue)-4].ID

	long := designtest.NowPlayingState()
	long.Queue[5].Item.Title = strings.Repeat("Dissolved Girl ", 6)
	long.Queue[6].Item.Title = strings.Repeat("Man Next Door ", 6)

	st := designtest.NowPlayingState()
	rateOnly := output.Device{Backend: "", Format: "float32", SampleRate: 48000}
	none := output.Device{Backend: "", Format: "", SampleRate: 0}

	// tests lists a state and the audio output with the words the view should draw from the info
	// column, keyed by row.
	tests := []struct {
		st     *playback.State
		wants  map[int]string
		device output.Device
		name   string
	}{
		{
			name: "idle", st: &playback.State{Volume: 1}, device: designtest.NowPlayingOutput,
			wants: map[int]string{
				3: "Nothing playing", 4: "", 5: "Pick something from your library", 7: "", 14: "", 15: "",
			},
		},
		{
			name: "a queue not started", st: &queued, device: designtest.NowPlayingOutput,
			wants: map[int]string{3: "Nothing playing", 7: "", 14: "UP NEXT", 15: "1 Dissolved Girl 6:05", 20: "6 (Exchange) 4:12"},
		},
		{
			name: "a radio station", st: &radio, device: designtest.NowPlayingOutput,
			wants: map[int]string{
				3: "Boards of Canada - Roygbiv", 4: "Groove Salad", 5: "", 7: "Source Internet radio",
				8: "Output ALSA default · 44.1 kHz · float32", 9: "", 14: "",
			},
		},
		{
			name: "a source the sidebar does not list", st: &unknown, device: designtest.NowPlayingOutput,
			wants: map[int]string{7: "Format MP3", 9: "Source Jellyfin"},
		},
		{
			name: "a track without a format", st: &bare, device: designtest.NowPlayingOutput,
			wants: map[int]string{
				7: "ReplayGain album −7.1 dB (peak 0.98)", 8: "Source Navidrome · music.home.lan",
				9: "Output ALSA default · 44.1 kHz · float32", 10: "",
			},
		},
		{
			name: "an album of several discs", st: &discs, device: designtest.NowPlayingOutput,
			wants: map[int]string{5: "Mezzanine · 1998 · disc 2 · track 3 of 9"},
		},
		{
			name: "an output that cannot tell its backend", st: &st, device: rateOnly,
			wants: map[int]string{10: "Output 48 kHz · float32"},
		},
		{
			name: "no output", st: &st, device: none,
			wants: map[int]string{9: "Source Navidrome · music.home.lan", 10: ""},
		},
		{
			name: "the last entry", st: &last, device: designtest.NowPlayingOutput,
			wants: map[int]string{3: "All I Need", 14: "", 15: ""},
		},
		{
			name: "a short up next list", st: &short, device: designtest.NowPlayingOutput,
			wants: map[int]string{15: "1 Sexy Boy 4:58", 17: "3 All I Need 4:28", 18: ""},
		},
		{
			name: "long titles", st: &long, device: designtest.NowPlayingOutput,
			wants: map[int]string{
				3:  "Dissolved Girl Dissolved Girl Dissolved Girl Dissolved…",
				15: "1 Man Next Door Man Next Door Man Next Door Man… 5:55",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := nowViewCanvasOn(t, nowViewBoardWidth, nowViewBoardHeight, tt.st, tt.device)
			rows := strings.Split(cv.Plain(), "\n")

			for row, want := range tt.wants {
				assert.Equal(t, want, nowViewWords(rows[row]), "row %d", row)
			}
		})
	}
}

// TestNowPlayingViewArt covers the cover art placeholder:
//   - 32 cells by 16 rows.
//   - two blank cells right of the border and a blank row above.
//   - the note glyph in its middle while nothing is current.
func TestNowPlayingViewArt(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()
	art := "│" + designtest.SGR(pal.Base) + "  " + designtest.SGR(pal.Art) + strings.Repeat(" ", artWidth) + designtest.SGR(pal.Base)
	rows := strings.Split(nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Render(), "\n")

	assert.NotContains(t, rows[1], designtest.SGR(pal.Art), "the row above the art")
	assert.NotContains(t, rows[2+artHeight], designtest.SGR(pal.Art), "the row below the art")

	for row := 2; row < 2+artHeight; row++ {
		assert.Contains(t, rows[row], art, "row %d", row)
	}

	idle := nowViewRows(t, nowViewBoardWidth, nowViewBoardHeight, &playback.State{Volume: 1})

	assert.Equal(t, style.GlyphNote, string([]rune(idle[9])[18]), "the note in the middle of the art")
	assert.Equal(t, " ", string([]rune(nowViewRows(t, nowViewBoardWidth, nowViewBoardHeight, &st)[9])[18]), "no note")
}

// TestNowPlayingViewFits covers the view in the other main panels it may fill, which are the full
// layout at 120x28, the full layout at 200x50 beside the Up next panel, and the compact layout at
// 80x24.
//
// The art and the up next list stop short of the bottom border. The text stops short of the right
// border, and no row inside loses its border.
func TestNowPlayingViewFits(t *testing.T) {
	t.Parallel()

	// tests lists a panel size with the last up next entry it shows, its row, and how many rows
	// the art takes.
	tests := []struct {
		name     string
		last     string
		width    int
		height   int
		lastRow  int
		artLines int
	}{
		{name: "120x28", width: 96, height: 21, last: "5 (Exchange) 4:12", lastRow: 19, artLines: artHeight},
		{name: "200x50", width: 136, height: 43, last: "6 Glory Box 5:06", lastRow: 20, artLines: artHeight},
		{name: "80x24", width: 80, height: 17, last: "1 Man Next Door 5:55", lastRow: 15, artLines: 14},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := designtest.Palette(t)
			st := designtest.NowPlayingState()
			rows := nowViewRows(t, tt.width, tt.height, &st)
			styled := strings.Split(nowViewCanvas(t, tt.width, tt.height, &st).Render(), "\n")

			assert.Equal(t, "╰"+strings.Repeat("─", tt.width-style.BorderCells)+"╯", rows[tt.height-1])

			for row := 1; row < tt.height-1; row++ {
				assert.True(t, strings.HasPrefix(rows[row], "│") && strings.HasSuffix(rows[row], " │"), "row %d", row)
			}

			art := 0

			for _, row := range styled {
				if strings.Contains(row, designtest.SGR(pal.Art)) {
					art++
				}
			}

			assert.Equal(t, tt.artLines, art, "art rows")
			assert.Equal(t, tt.last, nowViewWords(rows[tt.lastRow]), "the last entry")

			if below := tt.lastRow + 1; below < tt.height-1 {
				assert.Empty(t, nowViewWords(rows[below]), "below the last entry")
			}

			assert.True(t, strings.HasSuffix(rows[15], "5:55 │"), "the first entry's length: %q", rows[15])
		})
	}
}

// TestNowPlayingViewTiny covers panels too small for the view, whose whole border is drawn below
// the title:
//   - one with room for part of the art and none for the text.
//   - one with no room for the art either.
//   - one too narrow for the up next list beside its rows.
func TestNowPlayingViewTiny(t *testing.T) {
	t.Parallel()

	// tests lists a panel size.
	tests := []struct {
		name          string
		width, height int
	}{
		{name: "part of the art", width: 30, height: 6},
		{name: "no art", width: 3, height: 6},
		{name: "narrow and tall", width: 3, height: nowViewBoardHeight},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.NowPlayingState()
			rows := nowViewRows(t, tt.width, tt.height, &st)

			assert.Equal(t, "╰"+strings.Repeat("─", tt.width-style.BorderCells)+"╯", rows[tt.height-1])

			for row := 1; row < tt.height-1; row++ {
				assert.True(t, strings.HasPrefix(rows[row], "│") && strings.HasSuffix(rows[row], "│"), "row %d", row)
			}
		})
	}
}

// TestGainText covers the ReplayGain row's texts:
//   - the board's album gain with its peak.
//   - each source's name.
//   - no peak while it is not known.
//   - the limited note of a gain the clip limit lowered.
func TestGainText(t *testing.T) {
	t.Parallel()

	// tests lists each gain with the value and the note it reads.
	tests := []struct {
		name  string
		value string
		note  string
		gain  replaygain.Applied
	}{
		{
			name: "the board", value: "album  −7.1 dB  (peak 0.98)", note: "",
			gain: replaygain.Applied{DB: -7.1, Peak: 0.98, Source: replaygain.SourceAlbum, Limited: false},
		},
		{
			name: "a track gain", value: "track  +3.2 dB  (peak 0.71)", note: "",
			gain: replaygain.Applied{DB: 3.2, Peak: 0.712, Source: replaygain.SourceTrack, Limited: false},
		},
		{
			name: "a fallback gain", value: "fallback  −6.0 dB", note: "",
			gain: replaygain.Applied{DB: -6, Peak: 0, Source: replaygain.SourceFallback, Limited: false},
		},
		{
			name: "a limited gain", value: "track  −0.4 dB  (peak 1.05)", note: " · limited",
			gain: replaygain.Applied{DB: -0.42, Peak: 1.05, Source: replaygain.SourceTrack, Limited: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			value, note := gainText(tt.gain)

			assert.Equal(t, tt.value, value)
			assert.Equal(t, tt.note, note)
		})
	}
}
