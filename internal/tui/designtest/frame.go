// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// offscreenRows is how tall the canvas is that the frame readers draw a dialog on. No dialog is
// that tall, so none leaves a row out.
const offscreenRows = 200

// Control returns the place in a dialog's focus order of the control that shows text.
//
// The text must show as a whole run on the control, with only blank cells between it and the edges
// of the control's zone. So a label that holds the text, such as Server Name for Name, is passed
// over. So is the same text in a title or a line of copy. The topmost such run wins. It fails the
// test when no control shows the text.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//   - text: the text the control shows, such as a field's label or a button's.
//
// Returns:
//   - int: the place, as the dialog's Click takes it, or -1 when the test failed.
func Control(tb testing.TB, shown box.Drawer, text string) int {
	tb.Helper()

	cv := offscreen(tb, shown)
	plain := cv.Plain()

	for row, line := range strings.Split(plain, "\n") {
		before := ""

		for rest := line; ; {
			head, tail, found := strings.Cut(rest, text)
			if !found {
				break
			}

			before += head

			if at, whole := wholeRun(tb, cv, line, row, canvas.Width(before), text); whole {
				return at
			}

			before += text

			rest = tail
		}
	}

	require.Failf(tb, "no control shows the text", "%q\n%s", text, plain)

	return -1
}

// Focused returns the place in a dialog's focus order of the control drawn in focus.
//
// A field in focus draws the caret, and a button in focus underlines its label. The place is the
// one the [dialog.ControlZone] under those cells names. It fails the test unless exactly one
// control shows in focus.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//
// Returns:
//   - int: the place, as the dialog's Click takes it, or -1 when the test failed.
func Focused(tb testing.TB, shown box.Drawer) int {
	tb.Helper()

	cv := offscreen(tb, shown)
	rows := strings.Split(cv.Plain(), "\n")
	focused := map[int]bool{}

	for row := range cv.Height() {
		for col := range cv.Width() {
			if CellText(tb, rows[row], col) != style.GlyphCaret && !cv.StyleAt(col, row).Underline {
				continue
			}

			zone, marked := cv.Zones().At(col, row)
			if control, ok := zone.Tag.(dialog.ControlZone); marked && ok {
				focused[control.Index] = true
			}
		}
	}

	if len(focused) != 1 {
		require.Failf(tb, "one control shows in focus", "%d controls do\n%s", len(focused), cv.Plain())

		return -1
	}

	for at := range focused {
		return at
	}

	return -1
}

// Title returns the title a dialog draws in its top border.
//
// It fails the test unless the dialog draws its box with a title.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//
// Returns:
//   - string: the title, such as Remove ~/Music.
func Title(tb testing.TB, shown box.Drawer) string {
	tb.Helper()

	cv := offscreen(tb, shown)

	rect, ok := Box(cv)
	require.True(tb, ok, "the dialog draws its box")

	border := []rune(strings.Split(cv.Plain(), "\n")[rect.Row])[rect.Col : rect.Col+rect.Width]

	titled, found := strings.CutPrefix(string(border), "╭─ ")
	require.True(tb, found, "the top border holds a title: %s", string(border))

	title, _, found := strings.Cut(titled, " ─")
	require.True(tb, found, "the title ends on the border: %s", string(border))

	return title
}

// Rows returns the text of each row inside a dialog's border that holds any, top down.
//
// Each row is trimmed of the spaces around its text, and blank rows are left out.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//
// Returns:
//   - []string: the rows, such as a confirm dialog's lines and then its buttons.
func Rows(tb testing.TB, shown box.Drawer) []string {
	tb.Helper()

	cv := offscreen(tb, shown)

	rect, ok := Box(cv)
	require.True(tb, ok, "the dialog draws its box")

	lines := strings.Split(cv.Plain(), "\n")
	rows := make([]string, 0, rect.Height)

	for row := rect.Row + 1; row < rect.Row+rect.Height-1; row++ {
		inside := strings.TrimSpace(string([]rune(lines[row])[rect.Col+1 : rect.Col+rect.Width-1]))
		if inside != "" {
			rows = append(rows, inside)
		}
	}

	return rows
}

// Opened opens the dialog a spec opens for a view's ask, as the TUI does with the secrets store
// open.
//
// A spec may answer the ask with another ask, which it then gets in turn. When that ask is the
// secrets gate's, the spec gets the ask the gate delivers once the store is open. It fails the
// test when the spec takes none of them. It also fails when the spec answers one with neither a
// dialog nor an ask.
//
// Parameters:
//   - tb: the test.
//   - spec: the dialog package's spec.
//   - rt: the runtime the dialog runs its work with.
//   - msg: the view's ask.
//
// Returns:
//   - dialog.Dialog: the dialog.
//   - tea.Cmd: what the dialog starts as it opens, or nil.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func Opened(tb testing.TB, spec dialog.Spec, rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd) {
	tb.Helper()

	for {
		opened, cmd, ok := spec.Open(rt, msg)
		require.True(tb, ok, "the spec takes %T", msg)

		if opened != nil {
			return opened, cmd
		}

		require.NotNil(tb, cmd, "the spec answers %T with no dialog", msg)

		msg = cmd()
		if gate, gated := msg.(ask.SecretsMsg); gated {
			msg = gate.Then
		}
	}
}

// GapsBlank checks that every row a dialog names among its gaps holds nothing inside its border.
//
// So leaving the row out of a short area loses nothing. The dialog draws on a canvas taller than
// any dialog.
//
// Parameters:
//   - tb: the test.
//   - name: the dialog's state, which names each failure.
//   - shown: the dialog, which lists its gaps.
func GapsBlank(tb testing.TB, name string, shown box.Drawer) {
	tb.Helper()

	off := offscreen(tb, shown)

	rect, ok := Box(off)
	require.True(tb, ok, name)

	lister, listed := shown.(box.GapLister)
	require.True(tb, listed, name)

	rows := strings.Split(off.Plain(), "\n")

	for _, gap := range lister.Gaps() {
		require.Positive(tb, gap, name)
		require.Less(tb, gap, rect.Height-1, name)

		inside := string([]rune(rows[rect.Row+gap])[rect.Col+1 : rect.Col+rect.Width-1])
		assert.Equal(tb, strings.Repeat(" ", rect.Width-style.BorderCells), inside, "%s row %d", name, gap)
	}
}

// Box returns the box a dialog drew on a canvas, as the zone tagged with a [box.Zone] covers it.
//
// Parameters:
//   - cv: the canvas the dialog drew on.
//
// Returns:
//   - layout.Rect: the box, including its border.
//   - bool: whether the canvas holds a dialog's box.
func Box(cv *canvas.Canvas) (layout.Rect, bool) {
	for _, zone := range cv.Zones() {
		if _, ok := zone.Tag.(box.Zone); ok {
			return layout.Rect{Col: zone.Col, Row: zone.Row, Width: zone.Width, Height: zone.Height}, true
		}
	}

	return layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, false
}

// WarningRow draws a dialog over the rows above the player at 120x36. Server URL is the first
// field of a form. WarningRow returns the row under that field and the style of the row's first
// cell inside the dialog.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//   - width: the dialog's width.
//   - fields: how many fields the dialog's form asks for, which give it its height.
//
// Returns:
//   - string: the row's text inside the dialog, trimmed.
//   - canvas.Style: the style of its first cell.
func WarningRow(tb testing.TB, shown box.Drawer, width, fields int) (string, canvas.Style) {
	tb.Helper()

	pal := Palette(tb)
	area := DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	shown.Draw(cv, &area, pal)

	col := (area.Width-width)/layout.Halves + box.Inset
	row := (area.Height-form.Height(fields))/layout.Halves + form.Top + form.Stride - 1
	line := []rune(strings.Split(cv.Plain(), "\n")[row])

	return strings.TrimSpace(string(line[col : col+width-box.Insets])), cv.StyleAt(col, row)
}

// wholeRun reports whether text that starts at a cell of a row shows as a whole run on a control,
// and names the control.
//
// The run is whole when it is all the control's zone shows on the row, with only blank cells
// between it and the zone's edges.
//
// Parameters:
//   - tb: the test.
//   - cv: the canvas the dialog drew on.
//   - line: the row's plain text.
//   - row: the row.
//   - col: the column of the text's first cell.
//   - text: the text.
//
// Returns:
//   - int: the control's place in the focus order.
//   - bool: whether the text shows as a whole run on a control.
func wholeRun(tb testing.TB, cv *canvas.Canvas, line string, row, col int, text string) (int, bool) {
	tb.Helper()

	zone, marked := cv.Zones().At(col, row)

	control, ok := zone.Tag.(dialog.ControlZone)
	if !marked || !ok {
		return 0, false
	}

	var shown strings.Builder

	for at := zone.Col; at < zone.Col+zone.Width; at++ {
		shown.WriteString(CellText(tb, line, at))
	}

	return control.Index, strings.TrimSpace(shown.String()) == text
}

// offscreen draws a dialog on a canvas as wide as the 120x36 boards and taller than any dialog.
//
// Parameters:
//   - tb: the test.
//   - shown: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func offscreen(tb testing.TB, shown box.Drawer) *canvas.Canvas {
	tb.Helper()

	pal := Palette(tb)
	cv := canvas.New(boardWidth, offscreenRows, pal.Base)
	shown.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: boardWidth, Height: offscreenRows}, pal)

	return cv
}
