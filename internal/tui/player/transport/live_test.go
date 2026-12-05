// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawLiveTimes covers the lowest player's times for a station. The listening time shows
// where it fits left of the controls. The badge, or the short badge, shows where it fits right
// of them.
func TestDrawLiveTimes(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := radio.ScreenPlayback()
	st.Position = 4*time.Minute + 12*time.Second

	// The controls span columns 21 to 43, with the favorite star last, which gives way where the
	// short badge would not fit after it.
	tr := Transport{Center: 30, Row: 0, Gap: ModeGap, Edge: 0, Follows: FollowsTimes, Boxed: false}
	controls := "  4:12" + strings.Repeat(" ", 15) + "⇄   ▏◀  ▐ ▌  ▶▕  ↻ "

	// tests lists where the badge must end, with what the row holds after the repeat icon.
	tests := []struct {
		after string
		end   int
	}{
		{after: "  ☆   ● LIVE ", end: 53},
		{after: "  ☆   LIVE ", end: 51},
		{after: "   ● LIVE ", end: 50},
		{after: "", end: 46},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.end), func(t *testing.T) {
			t.Parallel()

			edged := tr
			edged.Edge = tt.end

			cv := canvas.New(tt.end, 1, pal.Base)
			Draw(cv, edged, &st, icon.StarOutline, nil, pal)
			drawLiveTimes(cv, edged, layout.Margin, &st, pal)

			want := controls + tt.after

			assert.Equal(t, want+strings.Repeat(" ", tt.end-canvas.Width(want)), cv.Plain())
		})
	}

	long := radio.ScreenPlayback()
	cv := canvas.New(40, 1, pal.Base)
	drawLiveTimes(cv, Transport{
		Center: 18, Row: 0, Gap: ModeGap, Edge: 40, Follows: FollowsTimes, Boxed: false,
	}, layout.Margin, &long, pal)
	assert.NotContains(t, cv.Plain(), "1:12:04", "a time that reaches the controls is left out")
}
