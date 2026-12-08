// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestNowPlayingViewGain covers the ReplayGain row between the Format and Source rows:
//   - the board's album gain with its peak.
//   - a track gain the clip limit lowered.
//   - a fallback gain with no peak.
//   - a gain cut before the panel's end.
//   - no row while ReplayGain is off, and the rows below it move up.
func TestNowPlayingViewGain(t *testing.T) {
	t.Parallel()

	// tests lists a gain and a panel width with the words the view should draw from the info
	// column, keyed by row.
	tests := []struct {
		wants map[int]string
		name  string
		gain  replaygain.Applied
		width int
	}{
		{
			name: "the board's album gain", width: nowViewBoardWidth,
			gain:  replaygain.Applied{DB: -7.1, Peak: 0.98, Source: replaygain.SourceAlbum, Limited: false},
			wants: map[int]string{7: "Format FLAC · 16-bit · 44.1 kHz · 1,011 kbps", 8: "ReplayGain album −7.1 dB (peak 0.98)"},
		},
		{
			name: "a track gain the clip limit lowered", width: nowViewBoardWidth,
			gain:  replaygain.Applied{DB: -0.34, Peak: 1.04, Source: replaygain.SourceTrack, Limited: true},
			wants: map[int]string{8: "ReplayGain track −0.3 dB (peak 1.04) · limited", 9: "Source Navidrome · music.home.lan"},
		},
		{
			name: "a fallback gain with no peak", width: nowViewBoardWidth,
			gain:  replaygain.Applied{DB: -6, Peak: 0, Source: replaygain.SourceFallback, Limited: false},
			wants: map[int]string{8: "ReplayGain fallback −6.0 dB", 9: "Source Navidrome · music.home.lan"},
		},
		{
			name: "a narrow panel", width: 85,
			gain:  replaygain.Applied{DB: 2.25, Peak: 0.5, Source: replaygain.SourceTrack, Limited: true},
			wants: map[int]string{8: "ReplayGain track +2.3 dB (peak 0.50) · l…"},
		},
		{
			name: "ReplayGain off", width: nowViewBoardWidth,
			gain: replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false},
			wants: map[int]string{
				7: "Format FLAC · 16-bit · 44.1 kHz · 1,011 kbps", 8: "Source Navidrome · music.home.lan",
				9: "Output ALSA default · 44.1 kHz · float32", 10: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.NowPlayingState()
			st.Gain = tt.gain
			rows := strings.Split(nowViewCanvasOn(t, tt.width, nowViewBoardHeight, &st, designtest.NowPlayingOutput).Plain(), "\n")

			for row, want := range tt.wants {
				assert.Equal(t, want, nowViewWords(rows[row]), "row %d", row)
			}

			assert.True(t, strings.HasSuffix(rows[8], " │"), "the border stays whole: %q", rows[8])
		})
	}
}

// TestNowPlayingViewGainColors covers the styles of the ReplayGain row. The label is dim and the
// value muted, as the board draws them. The limited note is dim after the value.
func TestNowPlayingViewGainColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()
	st.Gain = replaygain.Applied{DB: -0.3, Peak: 1.04, Source: replaygain.SourceTrack, Limited: true}
	row := strings.Split(nowViewCanvasOn(t, nowViewBoardWidth, nowViewBoardHeight, &st, designtest.NowPlayingOutput).Render(), "\n")[8]
	on := func(fg theme.Token) string {
		return designtest.StyleCode(t, pal.Style(fg, theme.Background, false))
	}

	assert.Equal(t, on(theme.TextDim), designtest.StyleAt(t, row, caption.GainLabel))
	assert.Equal(t, on(theme.TextMuted), designtest.StyleAt(t, row, "track  −0.3 dB  (peak 1.04)"))
	assert.Equal(t, on(theme.TextDim), designtest.StyleAt(t, row, "· limited"))
}

// TestScrobbleMarks covers the services the Scrobble row shows and their marks:
//   - Last.fm before ListenBrainz.
//   - only the services linked and on.
//   - none before the first report.
//   - each state of a play with its mark.
//   - a report of another play, which says nothing of the play on now.
func TestScrobbleMarks(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	dim := markLook{mark: style.GlyphStatus, tone: theme.TextDim}
	sent := markLook{mark: style.GlyphDone, tone: theme.Success}

	off := designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent)
	off.Services[0].On = false

	unlinked := designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent)
	unlinked.Services[1].Linked = false

	other := designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent)
	other.Entry++

	title := designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent)
	title.Stream = "Boards of Canada - Roygbiv"

	// tests lists a report with the marks it gives.
	tests := []struct {
		report *scrobble.Report
		name   string
		want   []scrobbleMark
	}{
		{name: "no report", report: &scrobble.Report{Stream: "", Services: nil, Entry: 0}, want: []scrobbleMark{}},
		{
			name: "sent", report: designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent),
			want: []scrobbleMark{{name: lastfmName, look: sent}, {name: listenBrainzName, look: sent}},
		},
		{
			name: "playing and counted", report: designtest.ScrobbleReport(&st, scrobble.PlayPlaying, scrobble.PlayCounted),
			want: []scrobbleMark{
				{name: lastfmName, look: markLook{mark: style.GlyphLoading, tone: theme.Accent}},
				{name: listenBrainzName, look: dim},
			},
		},
		{
			name: "queued and refused", report: designtest.ScrobbleReport(&st, scrobble.PlayQueued, scrobble.PlayRefused),
			want: []scrobbleMark{
				{name: lastfmName, look: markLook{mark: style.GlyphFailed, tone: theme.Error}},
				{name: listenBrainzName, look: markLook{mark: style.GlyphSignIn, tone: theme.Warning}},
			},
		},
		{
			name: "a play Last.fm does not take", report: designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlayNone),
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

			assert.Equal(t, tt.want, scrobbleMarks(tt.report, &st, serviceName))
		})
	}
}

// TestNowPlayingViewScrobble covers where the Scrobble row draws and what it says:
//   - below the Output row.
//   - moved up when a row above it has nothing to show.
//   - left out when no service is linked.
//   - cut before the panel's end.
func TestNowPlayingViewScrobble(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()

	bare := designtest.NowPlayingState()
	bare.Queue[5].Item.Format = audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}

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
			report: designtest.ScrobbleReport(&st, scrobble.PlayQueued, scrobble.PlayCounted),
			wants:  map[int]string{10: "Output ALSA default · 44.1 kHz · float32", 11: "Scrobble ◐ Last.fm ▲ ListenBrainz", 12: ""},
		},
		{
			name: "a track without a format", width: nowViewBoardWidth, st: &bare, report: designtest.ScrobbleReport(&bare, scrobble.PlaySent, scrobble.PlaySent),
			wants: map[int]string{9: "Output ALSA default · 44.1 kHz · float32", 10: "Scrobble ✓ Last.fm ✓ ListenBrainz", 11: ""},
		},
		{
			name: "nothing linked", width: nowViewBoardWidth, st: &st, report: nil,
			wants: map[int]string{10: "Output ALSA default · 44.1 kHz · float32", 11: ""},
		},
		{
			name: "a narrow panel", width: 70, st: &st, report: designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent),
			wants: map[int]string{11: "Scrobble ✓ Last.fm ✓ Lis…"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := nowViewCanvasFrom(t, tt.width, nowViewBoardHeight, tt.st, nowViewFrom(designtest.NowPlayingOutput, tt.report))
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

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()
	on := func(fg theme.Token) string {
		return designtest.StyleCode(t, pal.Style(fg, theme.Background, false))
	}

	// tests lists how the play stands with each service, with the colors of the Last.fm and
	// ListenBrainz marks.
	tests := []struct {
		name                 string
		lastfm, listenBrainz theme.Token
		report               *scrobble.Report
	}{
		{name: "sent", report: designtest.ScrobbleReport(&st, scrobble.PlaySent, scrobble.PlaySent), lastfm: theme.Success, listenBrainz: theme.Success},
		{
			name: "counted and playing", report: designtest.ScrobbleReport(&st, scrobble.PlayPlaying, scrobble.PlayCounted),
			lastfm: theme.Accent, listenBrainz: theme.TextDim,
		},
		{
			name: "refused and queued", report: designtest.ScrobbleReport(&st, scrobble.PlayQueued, scrobble.PlayRefused),
			lastfm: theme.Error, listenBrainz: theme.Warning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := nowViewFrom(designtest.NowPlayingOutput, tt.report)
			row := strings.Split(nowViewCanvasFrom(t, nowViewBoardWidth, nowViewBoardHeight, &st, from).Render(), "\n")[11]
			marks := scrobbleMarks(tt.report, &st, serviceName)
			split := strings.Index(row, lastfmName)

			assert.Equal(t, on(theme.TextDim), designtest.StyleAt(t, row, scrobbleLabel))
			assert.Equal(t, on(tt.lastfm), designtest.StyleAt(t, row[:split], marks[0].look.mark), "the Last.fm mark")
			assert.Equal(t, on(theme.TextMuted), designtest.StyleAt(t, row, lastfmName))
			assert.Equal(t, on(tt.listenBrainz), designtest.StyleAt(t, row[split:], marks[1].look.mark), "the ListenBrainz mark")
			assert.Equal(t, on(theme.TextMuted), designtest.StyleAt(t, row, listenBrainzName))
		})
	}
}

// TestScrobbleLegend covers the Scrobble row in each state drawn on the board of the scrobble
// legend, with both services in the one state:
//   - the mark in its color.
//   - the dim label, which starts twelve cells before the first mark.
//   - each name muted one cell after its mark.
//   - two cells between a name and the next mark.
func TestScrobbleLegend(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()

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

			from := nowViewFrom(designtest.NowPlayingOutput, designtest.ScrobbleReport(&st, tt.play, tt.play))
			cv := nowViewCanvasFrom(t, nowViewBoardWidth, nowViewBoardHeight, &st, from)
			row := []rune(strings.Split(cv.Plain(), "\n")[11])

			label := 1 + infoCol
			first := label + valueCol
			second := first + 2 + len(lastfmName) + scrobbleGap
			want := scrobbleLabel + "    " + tt.mark + " " + lastfmName + "  " + tt.mark + " " + listenBrainzName

			assert.Equal(t, want, string(row[label:label+len([]rune(want))]))

			for col, tone := range map[int]theme.Token{
				label: theme.TextDim, first: tt.tone, first + 2: theme.TextMuted, second: tt.tone, second + 2: theme.TextMuted,
			} {
				assert.Equal(t, pal.Style(tone, theme.Background, false), cv.StyleAt(col, 11), "column %d", col)
			}
		})
	}
}
