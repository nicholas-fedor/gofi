// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Loading copy, which no board shows yet. It follows the reconnecting mark of the live player.
const (
	// loadingText takes the elapsed time's place while the current entry opens.
	loadingText = "◐ loading"
	// loadingShort is loadingText where it does not fit.
	loadingShort = "◐"
)

// elapsedTexts returns the texts that show how far the current entry has played, longest first,
// with their style: the loading mark in the accent while the entry opens, and times, muted,
// otherwise.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how far the entry has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func elapsedTexts(st *playback.State, pal *palette, times ...string) ([]string, canvas.Style) {
	if st.Loading {
		return []string{loadingText, loadingShort}, pal.accent
	}

	return times, pal.muted
}

// fitted returns the first of texts narrower than room, or the last of them when none is.
//
// Parameters:
//   - texts: the candidates, widest first. There must be at least one.
//   - room: the cells the text must stay under.
//
// Returns:
//   - string: the text.
func fitted(texts []string, room int) string {
	for _, text := range texts {
		if canvas.Width(text) < room {
			return text
		}
	}

	return texts[len(texts)-1]
}
