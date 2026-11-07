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

// TestPlayerInset covers the player lining up under the divider label from 80 columns.
func TestPlayerInset(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Margin, Inset(labelMinWidth-1))
	assert.Equal(t, labelInset, Inset(labelMinWidth))
}

// TestDrawShort covers the player of windows too low for the queue. From six rows it shows the
// info line, the controls and the progress row. At five it shows the times beside the controls.
func TestDrawShort(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()

	cv := canvas.New(37, 7, pal.Base)
	DrawShort(cv, &st, testZones(), pal)
	assert.Equal(t, []string{
		"                                     ",
		"   Dissolved Girl · Massive Attack   ",
		"                                     ",
		"         ⇄   ▏◀  ▐ ▌  ▶▕   ↻  ♪ 72%  ",
		"                                     ",
		"  2:07 ━━━━━━━━●────────────── 6:05  ",
		"                                     ",
	}, strings.Split(cv.Plain(), "\n"))

	zone, found := cv.Zones().At(30, 3)
	require.True(t, found)
	assert.Equal(t, volumeTag{}, zone.Tag)

	low := canvas.New(37, 5, pal.Base)
	DrawShort(low, &st, testZones(), pal)
	assert.Equal(t, "  2:07   ⇄   ▏◀  ▐ ▌  ▶▕   ↻   6:05  ", strings.Split(low.Plain(), "\n")[3])
}

// TestDrawLine covers the one-line player below the divider: the info line, the boxed controls
// with the volume at the right, and the progress row on the last row.
func TestDrawLine(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(44, 8, pal.Base)

	DrawLine(cv, 2, Transport{Center: 22, Row: 5, Gap: ModeGap, Boxed: true, Icons: true}, &st, nil, testZones(), pal)

	assert.Equal(t, []string{
		"       Dissolved Girl · Massive Attack      ",
		"                                            ",
		"                   ╭─────╮                  ",
		"           ⇄   ▏◀  │ ▐ ▌ │  ▶▕  ↻    ♪ 72%  ",
		"                   ╰─────╯                  ",
		"  2:07 ━━━━━━━━━━●─────────────────── 6:05  ",
	}, strings.Split(cv.Plain(), "\n")[2:])

	zone, found := cv.Zones().At(20, 7)
	require.True(t, found)
	assert.Equal(t, seekTag{}, zone.Tag)
}
