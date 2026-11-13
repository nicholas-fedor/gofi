// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawDivider covers the rule above the player. It is labeled "Now playing" from 80 columns
// and bare below that.
func TestDrawDivider(t *testing.T) {
	t.Parallel()

	// labelRule is the rule's length after the label in the narrowest labeled window.
	labelRule := layout.LabelMinWidth - layout.Margin - canvas.Width(NowPlayingLabel)

	// tests covers the narrowest labeled window and one column narrower.
	tests := []struct {
		name  string
		want  string
		width int
	}{
		{
			name:  "labeled",
			width: layout.LabelMinWidth,
			want:  strings.Repeat("─", layout.Margin) + NowPlayingLabel + strings.Repeat("─", labelRule),
		},
		{
			name:  "bare",
			width: layout.LabelMinWidth - 1,
			want:  strings.Repeat("─", layout.LabelMinWidth-1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := canvas.New(tt.width, 1, pal.Base)

			DrawDivider(cv, 0, pal)

			assert.Equal(t, tt.want, cv.Plain())
			assert.Equal(t, pal.Border, cv.StyleAt(0, 0), "the rule")
		})
	}
}

// TestDrawNextLabel covers the "Next" label at the right of the divider, mirroring "Now playing"
// at the left. The label's cells take the zone that opens the Queue view.
func TestDrawNextLabel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(100, 14, pal.Base)

	DrawDivider(cv, 10, pal)
	DrawNextLabel(cv, 10, testZones(), pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "── Now playing ───────────────────────────────────────────────────────────────────────────── Next ──", rows[10])

	zones := cv.Zones()

	zone, found := zones.At(94, 10)
	require.True(t, found)
	assert.Equal(t, queueViewTag{}, zone.Tag)

	_, found = zones.At(98, 10)
	assert.False(t, found, "the rule past the label")
}
