// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Title is the panel name.
const Title = "Search"

// Draw draws the Search panel with its title and counts, and the results inside it.
//
// The bottom border tells the rows that show while one source is searched. A click on a result
// selects it and a double-click plays or opens it. A click on a group's header searches its source
// alone, or every source again while one is searched.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: which matches are favorites.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title:      Title,
		Count:      s.list.Counts(),
		Picked:     "",
		Footer:     s.list.Footer(area.Height - style.BorderCells),
		Toolbar:    nil,
		Menus:      nil,
		Background: theme.Background,
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}, pal)

	s.list.Draw(cv, &inside, frame.Marks, pal)
}
