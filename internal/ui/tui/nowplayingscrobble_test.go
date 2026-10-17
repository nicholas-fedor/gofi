// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// nowViewFrom returns what the view reads beside the current track: the board's sources, the
// audio output, and the scrobbler's report, or a report of nothing linked for nil.
func nowViewFrom(output audio.Device, report *scrobble.Report) *nowViewSources {
	if report == nil {
		report = &scrobble.Report{Stream: "", Services: nil, Entry: 0}
	}

	return &nowViewSources{scrobble: report, lineup: designMenu(), output: output}
}

// nowViewReport returns a report of the play on now in st, with both services linked and on,
// ListenBrainz first as the scrobbler lists them.
func nowViewReport(st *playback.State, listenBrainz, lastfm scrobble.PlayState) *scrobble.Report {
	return &scrobble.Report{Stream: st.StreamTitle, Entry: st.Current, Services: []scrobble.ServiceReport{
		{Service: scrobble.ListenBrainz, Queued: 0, Play: listenBrainz, Linked: true, On: true, Failing: false},
		{Service: scrobble.Lastfm, Queued: 0, Play: lastfm, Linked: true, On: true, Failing: false},
	}}
}

// nowViewScrobbled returns the board's report: the play on now in st sent to both services.
func nowViewScrobbled(st *playback.State) *scrobble.Report {
	return nowViewReport(st, scrobble.PlaySent, scrobble.PlaySent)
}

// nowViewCanvasFrom draws the view alone on a canvas the size of its panel, with the panel at
// the canvas's origin, reading from beside the current track.
func nowViewCanvasFrom(t *testing.T, width, height int, st *playback.State, from *nowViewSources) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.Base)

	drawNowPlayingView(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, st, from, nil, pal)

	return cv
}

// TestScrobbleMarks covers the services the Scrobble row shows and their marks: Last.fm before
// ListenBrainz, only the services linked and on, none before the first report, each state of
// a play with its mark, and a report of another play, which says nothing of the play on now.
func TestScrobbleMarks(t *testing.T) {
	t.Parallel()

	st := nowViewState()
	dim := statusLook{mark: style.GlyphStatus, word: "", tone: theme.TextDim}
	sent := statusLook{mark: style.GlyphDone, word: "", tone: theme.Success}

	off := nowViewScrobbled(&st)
	off.Services[0].On = false

	unlinked := nowViewScrobbled(&st)
	unlinked.Services[1].Linked = false

	other := nowViewScrobbled(&st)
	other.Entry++

	title := nowViewScrobbled(&st)
	title.Stream = "Boards of Canada - Roygbiv"

	// tests lists a report with the marks it gives.
	tests := []struct {
		report *scrobble.Report
		name   string
		want   []scrobbleMark
	}{
		{name: "no report", report: &scrobble.Report{Stream: "", Services: nil, Entry: 0}, want: []scrobbleMark{}},
		{
			name: "sent", report: nowViewScrobbled(&st),
			want: []scrobbleMark{{name: lastfmName, look: sent}, {name: listenBrainzName, look: sent}},
		},
		{
			name: "playing and counted", report: nowViewReport(&st, scrobble.PlayPlaying, scrobble.PlayCounted),
			want: []scrobbleMark{
				{name: lastfmName, look: statusLook{mark: style.GlyphLoading, word: "", tone: theme.Accent}},
				{name: listenBrainzName, look: dim},
			},
		},
		{
			name: "queued and refused", report: nowViewReport(&st, scrobble.PlayQueued, scrobble.PlayRefused),
			want: []scrobbleMark{
				{name: lastfmName, look: statusLook{mark: style.GlyphFailed, word: "", tone: theme.Error}},
				{name: listenBrainzName, look: statusLook{mark: style.GlyphSignIn, word: "", tone: theme.Warning}},
			},
		},
		{
			name: "a play Last.fm does not take", report: nowViewReport(&st, scrobble.PlaySent, scrobble.PlayNone),
			want: []scrobbleMark{{name: lastfmName, look: dim}, {name: listenBrainzName, look: sent}},
		},
		{name: "ListenBrainz off", report: off, want: []scrobbleMark{{name: lastfmName, look: sent}}},
		{name: "Last.fm not linked", report: unlinked, want: []scrobbleMark{{name: listenBrainzName, look: sent}}},
		{
			name: "another entry", report: other,
			want: []scrobbleMark{{name: lastfmName, look: dim}, {name: listenBrainzName, look: dim}},
		},
		{
			name: "another title on the stream", report: title,
			want: []scrobbleMark{{name: lastfmName, look: dim}, {name: listenBrainzName, look: dim}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, scrobbleMarks(tt.report, &st))
		})
	}
}

// TestNowPlayingViewScrobble covers where the Scrobble row draws and what it says: below the
// Output row, moved up when a row above it has nothing to show, left out when no service is
// linked, and cut before the panel's end.
func TestNowPlayingViewScrobble(t *testing.T) {
	t.Parallel()

	st := nowViewState()

	bare := nowViewState()
	bare.Queue[5].Item.Format = playback.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}

	// tests lists a panel width, a state and a report, with the words the view should draw from
	// the info column, keyed by row.
	tests := []struct {
		st     *playback.State
		report *scrobble.Report
		wants  map[int]string
		name   string
		width  int
	}{
		{
			name: "queued and counted", width: nowViewBoardWidth, st: &st,
			report: nowViewReport(&st, scrobble.PlayQueued, scrobble.PlayCounted),
			wants:  map[int]string{10: "Output ALSA default · 44.1 kHz · float32", 11: "Scrobble ◐ Last.fm ▲ ListenBrainz", 12: ""},
		},
		{
			name: "a track without a format", width: nowViewBoardWidth, st: &bare, report: nowViewScrobbled(&bare),
			wants: map[int]string{9: "Output ALSA default · 44.1 kHz · float32", 10: "Scrobble ✓ Last.fm ✓ ListenBrainz", 11: ""},
		},
		{
			name: "nothing linked", width: nowViewBoardWidth, st: &st, report: nil,
			wants: map[int]string{10: "Output ALSA default · 44.1 kHz · float32", 11: ""},
		},
		{
			name: "a narrow panel", width: 70, st: &st, report: nowViewScrobbled(&st),
			wants: map[int]string{11: "Scrobble ✓ Last.fm ✓ Lis…"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := nowViewCanvasFrom(t, tt.width, nowViewBoardHeight, tt.st, nowViewFrom(nowViewOutput, tt.report))
			rows := strings.Split(cv.Plain(), "\n")

			for row, want := range tt.wants {
				assert.Equal(t, want, nowViewWords(rows[row]), "row %d", row)
			}

			assert.True(t, strings.HasSuffix(rows[11], " │"), "the border stays whole: %q", rows[11])
		})
	}
}

// TestNowPlayingViewScrobbleColors covers the styles of the Scrobble row on the 120x36 board:
// the label dim, each mark in its state's color, and the names muted.
func TestNowPlayingViewScrobbleColors(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := nowViewState()
	on := func(fg theme.Token) string {
		return styleCode(t, pal.Style(fg, theme.Background, false))
	}

	// tests lists how the play stands with each service, with the colors of the Last.fm and
	// ListenBrainz marks.
	tests := []struct {
		name                 string
		lastfm, listenBrainz theme.Token
		report               *scrobble.Report
	}{
		{name: "sent", report: nowViewScrobbled(&st), lastfm: theme.Success, listenBrainz: theme.Success},
		{
			name: "counted and playing", report: nowViewReport(&st, scrobble.PlayPlaying, scrobble.PlayCounted),
			lastfm: theme.Accent, listenBrainz: theme.TextDim,
		},
		{
			name: "refused and queued", report: nowViewReport(&st, scrobble.PlayQueued, scrobble.PlayRefused),
			lastfm: theme.Error, listenBrainz: theme.Warning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := nowViewFrom(nowViewOutput, tt.report)
			row := strings.Split(nowViewCanvasFrom(t, nowViewBoardWidth, nowViewBoardHeight, &st, from).Render(), "\n")[11]
			marks := scrobbleMarks(tt.report, &st)
			split := strings.Index(row, lastfmName)

			assert.Equal(t, on(theme.TextDim), styleAt(t, row, nowViewScrobbleLabel))
			assert.Equal(t, on(tt.lastfm), styleAt(t, row[:split], marks[0].look.mark), "the Last.fm mark")
			assert.Equal(t, on(theme.TextMuted), styleAt(t, row, lastfmName))
			assert.Equal(t, on(tt.listenBrainz), styleAt(t, row[split:], marks[1].look.mark), "the ListenBrainz mark")
			assert.Equal(t, on(theme.TextMuted), styleAt(t, row, listenBrainzName))
		})
	}
}

// TestScrobbleLegend covers the Scrobble row in each state the scrobble legend board draws, with
// both services in the one state: the mark in its color, the label dim twelve cells before the
// first mark, each name muted one cell after its mark, and two cells between a name and the next
// mark.
func TestScrobbleLegend(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := nowViewState()

	// tests lists each of the legend's rows with the play's state, the mark and its color.
	tests := []struct {
		name string
		mark string
		play scrobble.PlayState
		tone theme.Token
	}{
		{name: "playing", play: scrobble.PlayPlaying, mark: "●", tone: theme.TextDim},
		{name: "not taken", play: scrobble.PlayNone, mark: "●", tone: theme.TextDim},
		{name: "counted and sending", play: scrobble.PlayCounted, mark: "◐", tone: theme.Accent},
		{name: "sent", play: scrobble.PlaySent, mark: "✓", tone: theme.Success},
		{name: "queued after a failure", play: scrobble.PlayQueued, mark: "▲", tone: theme.Warning},
		{name: "refused", play: scrobble.PlayRefused, mark: "×", tone: theme.Error},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := nowViewFrom(nowViewOutput, nowViewReport(&st, tt.play, tt.play))
			cv := nowViewCanvasFrom(t, nowViewBoardWidth, nowViewBoardHeight, &st, from)
			row := []rune(strings.Split(cv.Plain(), "\n")[11])

			label := 1 + nowViewInfoCol
			first := label + nowViewValueCol
			second := first + 2 + len(lastfmName) + scrobbleGap
			want := nowViewScrobbleLabel + "    " + tt.mark + " " + lastfmName + "  " + tt.mark + " " + listenBrainzName

			assert.Equal(t, want, string(row[label:label+len([]rune(want))]))

			for col, tone := range map[int]theme.Token{
				label: theme.TextDim, first: tt.tone, first + 2: theme.TextMuted, second: tt.tone, second + 2: theme.TextMuted,
			} {
				assert.Equal(t, pal.Style(tone, theme.Background, false), cv.StyleAt(col, 11), "column %d", col)
			}
		})
	}
}
