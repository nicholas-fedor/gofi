// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestNowPlayingViewGain covers the ReplayGain row between the Format and Source rows:
//   - the board's album gain with its peak.
//   - a track gain the clip limit lowered.
//   - a fallback gain with no peak.
//   - a gain cut before the panel's end.
//   - no row while ReplayGain is off, so the rows below it move up.
func TestNowPlayingViewGain(t *testing.T) {
	t.Parallel()

	// tests lists a gain and a panel width with the words the view should draw from the info
	// column, keyed by row.
	tests := []struct {
		wants map[int]string
		name  string
		gain  playback.AppliedGain
		width int
	}{
		{
			name: "the board's album gain", width: nowViewBoardWidth,
			gain:  playback.AppliedGain{DB: -7.1, Peak: 0.98, Source: playback.GainFromAlbum, Limited: false},
			wants: map[int]string{7: "Format FLAC · 16-bit · 44.1 kHz · 1,011 kbps", 8: "ReplayGain album −7.1 dB (peak 0.98)"},
		},
		{
			name: "a track gain the clip limit lowered", width: nowViewBoardWidth,
			gain:  playback.AppliedGain{DB: -0.34, Peak: 1.04, Source: playback.GainFromTrack, Limited: true},
			wants: map[int]string{8: "ReplayGain track −0.3 dB (peak 1.04) · limited", 9: "Source Navidrome · music.home.lan"},
		},
		{
			name: "a fallback gain with no peak", width: nowViewBoardWidth,
			gain:  playback.AppliedGain{DB: -6, Peak: 0, Source: playback.GainFromFallback, Limited: false},
			wants: map[int]string{8: "ReplayGain fallback −6.0 dB", 9: "Source Navidrome · music.home.lan"},
		},
		{
			name: "a narrow panel", width: 85,
			gain:  playback.AppliedGain{DB: 2.25, Peak: 0.5, Source: playback.GainFromTrack, Limited: true},
			wants: map[int]string{8: "ReplayGain track +2.3 dB (peak 0.50) · l…"},
		},
		{
			name: "ReplayGain off", width: nowViewBoardWidth,
			gain: playback.AppliedGain{DB: 0, Peak: 0, Source: playback.GainNone, Limited: false},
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
	st.Gain = playback.AppliedGain{DB: -0.3, Peak: 1.04, Source: playback.GainFromTrack, Limited: true}
	row := strings.Split(nowViewCanvasOn(t, nowViewBoardWidth, nowViewBoardHeight, &st, designtest.NowPlayingOutput).Render(), "\n")[8]
	on := func(fg theme.Token) string {
		return designtest.StyleCode(t, pal.Style(fg, theme.Background, false))
	}

	assert.Equal(t, on(theme.TextDim), designtest.StyleAt(t, row, caption.GainLabel))
	assert.Equal(t, on(theme.TextMuted), designtest.StyleAt(t, row, "track  −0.3 dB  (peak 1.04)"))
	assert.Equal(t, on(theme.TextDim), designtest.StyleAt(t, row, "· limited"))
}
