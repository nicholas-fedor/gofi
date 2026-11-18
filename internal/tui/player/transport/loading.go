// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Loading copy, from the loading boards. It follows the reconnecting mark of the live player.
const (
	// loadingText takes the elapsed time's place while the current entry opens.
	loadingText = style.GlyphLoading + " loading"
	// loadingShort is the loading mark alone, where the full text does not fit.
	loadingShort = style.GlyphLoading
)

// ElapsedTexts returns the texts that show how far the current entry has played, longest first,
// with their style.
//
// While the entry opens, they are the loading mark in the accent. Otherwise they are the times,
// muted.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how far the entry has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func ElapsedTexts(st *playback.State, pal *style.Palette, times ...string) ([]string, canvas.Style) {
	if st.Loading {
		return []string{loadingText, loadingShort}, pal.Accent
	}

	return times, pal.Muted
}
