// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"

// FirstFit returns the first of texts narrower than room, or the last of them when none is.
//
// Parameters:
//   - texts: the candidates, widest first. There must be at least one.
//   - room: the cells the text must stay under.
//
// Returns:
//   - string: the text.
func FirstFit(texts []string, room int) string {
	for _, text := range texts {
		if canvas.Width(text) < room {
			return text
		}
	}

	return texts[len(texts)-1]
}
