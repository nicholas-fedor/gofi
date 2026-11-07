// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestLoadingMarkStyle covers the loading mark drawing in the accent where the elapsed time draws
// muted. That is in the progress row and beside the controls of the lowest player. The elapsed
// time comes back once the track has opened.
func TestLoadingMarkStyle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	st.Loading = true

	row := canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, testZones(), pal)
	require.True(t, strings.HasPrefix(row.Plain(), "◐ loading ━"), row.Plain())
	assert.Equal(t, pal.Accent, row.StyleAt(0, 0), "the mark is in the accent")

	low := canvas.New(49, 1, pal.Base)
	drawTimes(low, Transport{Center: 30, Row: 0, Gap: ModeGap, Boxed: false, Icons: false}, layout.Margin, 49, &st, pal)
	require.True(t, strings.HasPrefix(low.Plain(), "  ◐ loading"), low.Plain())
	assert.Equal(t, pal.Accent, low.StyleAt(layout.Margin, 0))

	st.Loading = false

	row = canvas.New(40, 1, pal.Base)
	drawProgress(row, 0, 0, 40, &st, testZones(), pal)
	assert.NotContains(t, row.Plain(), loadingShort, "the elapsed time is back")
	assert.Equal(t, pal.Muted, row.StyleAt(0, 0))
}

// TestElapsedTexts covers the texts in the elapsed time's place. The times show muted. While the
// entry opens, the loading mark and its short form show in the accent.
func TestElapsedTexts(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	texts, paint := elapsedTexts(&playback.State{}, pal, "1:12:04 listening", "1:12:04")
	assert.Equal(t, []string{"1:12:04 listening", "1:12:04"}, texts)
	assert.Equal(t, pal.Muted, paint)

	texts, paint = elapsedTexts(&playback.State{Loading: true}, pal, "0:00")
	assert.Equal(t, []string{loadingText, loadingShort}, texts)
	assert.Equal(t, pal.Accent, paint)

	assert.Equal(t, loadingText, style.FirstFit(texts, 10))
	assert.Equal(t, loadingShort, style.FirstFit(texts, 9), "the text must leave a cell")
	assert.Equal(t, loadingShort, style.FirstFit(texts, 0), "the last text when none fits")
}
