// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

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
