// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestEndTime covers the time at the end of a player's progress: the length, or after a click the
// time left after a minus sign, never below zero. An entry of no known length shows 0:00 either
// way. A click turns each to the other.
func TestEndTime(t *testing.T) {
	t.Parallel()

	st := &playback.State{Position: 2*time.Minute + 7*time.Second, Duration: 6*time.Minute + 5*time.Second}

	assert.Equal(t, "6:05", EndText(st, EndLength))
	assert.Equal(t, "-3:58", EndText(st, EndLeft))

	st.Position = 7 * time.Minute
	assert.Equal(t, "-0:00", EndText(st, EndLeft), "never below zero")

	assert.Equal(t, "0:00", EndText(&playback.State{}, EndLeft), "no known length")

	assert.Equal(t, EndLeft, EndLength.Toggled())
	assert.Equal(t, EndLength, EndLeft.Toggled())
}

// TestElapsedTexts covers the texts in the elapsed time's place. The times show muted. While the
// entry opens, the loading mark and its short form show in the accent.
func TestElapsedTexts(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

	texts, paint := ElapsedTexts(&playback.State{}, pal, "1:12:04 listening", "1:12:04")
	assert.Equal(t, []string{"1:12:04 listening", "1:12:04"}, texts)
	assert.Equal(t, pal.Muted, paint)

	texts, paint = ElapsedTexts(&playback.State{Loading: true}, pal, "0:00")
	assert.Equal(t, []string{loadingText, loadingShort}, texts)
	assert.Equal(t, pal.Accent, paint)

	assert.Equal(t, loadingText, style.FirstFit(texts, 10))
	assert.Equal(t, loadingShort, style.FirstFit(texts, 9), "the text must leave a cell")
	assert.Equal(t, loadingShort, style.FirstFit(texts, 0), "the last text when none fits")
}
