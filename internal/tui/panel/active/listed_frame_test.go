// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// plainFrame draws the TUI's current frame as plain text.
func plainFrame(r *rig.Rig) string {
	return strings.Join(r.Lines(), "\n")
}

// firstRow returns the frame row of the Albums view's first album, two rows below its header.
//
// Parameters:
//   - r: the TUI, showing the Albums view.
//
// Returns:
//   - int: the row.
func firstRow(r *rig.Rig) int {
	_, header := r.Cell("│  Album ")

	return header + 2
}

// cursorRows returns the frame rows that start in the selection's colors at the left edge of the
// main panel, which is where the list draws its cursor row.
//
// Parameters:
//   - t: the test.
//   - r: the TUI.
//
// Returns:
//   - []int: the rows, top down.
func cursorRows(t *testing.T, r *rig.Rig) []int {
	t.Helper()

	selected := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, false))

	var rows []int

	for at, row := range r.Rows() {
		if designtest.CellStyle(t, row, 1) == selected {
			rows = append(rows, at)
		}
	}

	return rows
}

// menuRows returns the entries of the open source menu, top down, as plain text without the menu's borders.
//
// An entry starts with its source's status mark and then its name.
//
// Parameters:
//   - r: the TUI, in a layout without the sidebar.
//
// Returns:
//   - []string: the entries, or none while no menu is open.
func menuRows(r *rig.Rig) []string {
	var rows []string

	for _, line := range r.Lines() {
		for cell := range strings.SplitSeq(line, "│") {
			if entry := strings.TrimSpace(cell); menuEntry(entry) {
				rows = append(rows, entry)
			}
		}
	}

	return rows
}

// menuEntry reports whether text is an entry of the source menu.
//
// An entry is a status mark followed by the name of one of the sources the menu lists.
//
// Parameters:
//   - text: the text, without the menu's borders.
//
// Returns:
//   - bool: whether it is an entry.
func menuEntry(text string) bool {
	for _, mark := range []string{style.GlyphStatus, style.GlyphSignIn, style.GlyphFailed} {
		for _, name := range []string{localName, "server 1", "server 2"} {
			if text == mark+" "+name || strings.HasPrefix(text, mark+" "+name+" ") {
				return true
			}
		}
	}

	return false
}

// menuCursor returns the name of the source on the open menu's cursor, whose entry shows in the
// selection's colors.
//
// Parameters:
//   - t: the test.
//   - r: the TUI.
//
// Returns:
//   - string: the source's name, or "" when no entry is under the cursor.
func menuCursor(t *testing.T, r *rig.Rig) string {
	t.Helper()

	selected := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, false))

	for _, name := range []string{localName, "server 1", "server 2"} {
		if menuMarkStyle(t, r, name) == selected {
			return name
		}
	}

	return ""
}

// menuMarkStyle returns the escape sequence the open menu draws the status mark of a source with.
//
// It fails the test when the menu lists no such source.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, in a layout without the sidebar.
//   - name: the source's name.
//
// Returns:
//   - string: the escape sequence.
func menuMarkStyle(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	rows := r.Rows()

	for at, line := range r.Lines() {
		for _, mark := range []string{style.GlyphStatus, style.GlyphSignIn, style.GlyphFailed} {
			if before, _, ok := strings.Cut(line, mark+" "+name+" "); ok {
				return designtest.CellStyle(t, rows[at], canvas.Width(before))
			}
		}
	}

	require.Failf(t, "source not in the menu", "%q in\n%s", name, plainFrame(r))

	return ""
}

// markStyle returns the escape sequence of a status mark in a color on the menu's surface.
//
// Parameters:
//   - t: the test.
//   - tone: the mark's color.
//
// Returns:
//   - string: the escape sequence.
func markStyle(t *testing.T, tone theme.Token) string {
	t.Helper()

	return designtest.SGR(designtest.Palette(t).Style(tone, theme.Surface, false))
}

// sidebarCount returns the count the sidebar shows beside a source.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, in a layout with the sidebar.
//   - name: the source's name.
//
// Returns:
//   - int: the count, or -1 when the sidebar shows none.
func sidebarCount(t *testing.T, r *rig.Rig, name string) int {
	t.Helper()

	for _, line := range r.Lines() {
		cells := strings.Split(line, "│")
		if len(cells) < 2 {
			continue
		}

		_, label, ok := strings.Cut(cells[1], style.GlyphStatus+" "+name+" ")
		if !ok {
			continue
		}

		label = strings.TrimSpace(label)
		if label == "" {
			return -1
		}

		count, err := strconv.Atoi(strings.ReplaceAll(label, ",", ""))
		require.NoError(t, err, "the label %q is a count", label)

		return count
	}

	require.Failf(t, "source not in the sidebar", "%q in\n%s", name, plainFrame(r))

	return -1
}

// frameRow returns the row of the frame text first shows on, as plain text.
//
// Parameters:
//   - t: the test.
//   - r: the TUI.
//   - text: the text.
//
// Returns:
//   - string: the row.
func frameRow(t *testing.T, r *rig.Rig, text string) string {
	t.Helper()

	_, row := r.Cell(text)

	return r.Lines()[row]
}
