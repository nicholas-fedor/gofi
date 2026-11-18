// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// Toast is a toast as the frame shows it.
type Toast struct {
	// Title is the text after the mark in the top border.
	Title string
	// Body is the text inside the box, without the blank cells after it.
	Body string
}

// toastRows is how many rows a toast takes: its top border, its body and its bottom border.
const toastRows = 3

// Toasts returns the toasts the frame shows, top down.
//
// A toast is a box three rows tall. Its top border holds a mark one cell wide and the title. Its
// one row inside holds the body.
//
// Returns:
//   - []Toast: the toasts, or nil when none shows.
func (r *Rig) Toasts() []Toast {
	lines := r.Lines()

	var shown []Toast

	for row := 0; row+toastRows <= len(lines); row++ {
		rest, col := lines[row], 0

		for {
			before, after, ok := strings.Cut(rest, "╭")
			if !ok {
				break
			}

			col += canvas.Width(before)

			if toast, ok := toastAt(lines[row:row+toastRows], col); ok {
				shown = append(shown, toast)
			}

			rest, col = after, col+1
		}
	}

	return shown
}

// toastAt reads the toast whose top left corner sits at a column of the first of three rows.
//
// Parameters:
//   - rows: the toast's rows, as plain text.
//   - col: the column of the top left corner.
//
// Returns:
//   - Toast: the toast.
//   - bool: whether the rows show a toast there.
func toastAt(rows []string, col int) (Toast, bool) {
	none := Toast{Title: "", Body: ""}

	border, _, closed := strings.Cut(ansi.Cut(rows[0], col, canvas.Width(rows[0])), "╮")
	width := canvas.Width(border) + 1

	inner, open := strings.CutPrefix(border, "╭─ ")
	mark, titled, marked := strings.Cut(inner, " ")
	title, trail, ruled := strings.Cut(titled, " ─")

	if !closed || !open || !marked || !ruled || canvas.Width(mark) != 1 || strings.Trim(trail, "─") != "" {
		return none, false
	}

	body, opened := strings.CutPrefix(ansi.Cut(rows[1], col, col+width), "│ ")
	body, shut := strings.CutSuffix(body, " │")
	bottom := ansi.Cut(rows[2], col, col+width)

	// The bottom rule runs under the top border, less its left corner.
	rule := strings.Repeat("─", canvas.Width(border)-1)

	if !opened || !shut || bottom != "╰"+rule+"╯" {
		return none, false
	}

	return Toast{Title: title, Body: strings.TrimRight(body, " ")}, true
}
