// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestToolbarCol covers the column the toolbar starts at, which the drawn border agrees with, in:
//   - a panel whose count keeps free cells.
//   - one whose count fills them.
//   - one without a count.
func TestToolbarCol(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 3, Row: 0, Width: 90, Height: 4}
	toolbar := []Segment{{Style: pal.Text, Text: " ≡ List "}, {Style: pal.Text, Text: " ▦ Grid "}}

	for _, count := range []string{"", "12", "1,046", "123,456"} {
		spec := Panel{
			Title: "Albums", Count: count, Picked: "", Footer: "", Background: theme.Background, Toolbar: toolbar, Menus: nil,
			CountCells: 6, Dashes: 2, Focused: true,
		}

		cv := canvas.New(100, 4, pal.Base)
		DrawPanel(cv, &area, &spec, pal)

		top := []rune(strings.Split(cv.Plain(), "\n")[0])
		assert.Equal(t, toolbar[0].Text+toolbar[1].Text,
			string(top[toolbarCol(&area, &spec):toolbarCol(&area, &spec)+16]), "count %q", count)
	}
}

// TestMarkToolbar covers each toolbar segment taking the tag given for it, from the column the
// toolbar starts at. A segment past the tags, or one whose tag is nil, takes none.
func TestMarkToolbar(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 3, Row: 0, Width: 90, Height: 4}
	spec := Panel{
		Title: "Albums", Count: "", Picked: "", Footer: "", Background: theme.Background, Menus: nil, CountCells: 6, Dashes: 2,
		Toolbar: []Segment{
			{Style: pal.Text, Text: " ≡ List "}, {Style: pal.Text, Text: " ▦ Grid "}, {Style: pal.Text, Text: " more "},
		},
		Focused: true,
	}

	cv := canvas.New(100, 4, pal.Base)
	MarkToolbar(cv, &area, &spec, []any{"list", nil})

	zones := cv.Zones()
	require.Len(t, zones, 1)
	assert.Equal(t, "list", zones[0].Tag)
	assert.Equal(t, toolbarCol(&area, &spec), zones[0].Cells.Col)
	assert.Equal(t, canvas.Width(" ≡ List "), zones[0].Cells.Width)
}

// TestDrawPanel covers a drawn panel:
//   - its rounded border with the title, the count and the footer in it.
//   - the inside it returns.
//   - the focus colors, which a blurred palette leaves out.
func TestDrawPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 1, Row: 1, Width: 30, Height: 5}
	spec := Panel{
		Title: "Queue", Count: "12", Picked: "", Footer: "1–3 of 12", Background: theme.Background, Toolbar: nil,
		Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}

	cv := canvas.New(32, 7, pal.Base)
	inside := DrawPanel(cv, &area, &spec, pal)

	assert.Equal(t, layout.Rect{Col: 2, Row: 2, Width: 28, Height: 3}, inside)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, " ╭─ Queue 12 ─────────────────╮", strings.TrimRight(rows[1], " "))
	assert.Equal(t, " │                            │", strings.TrimRight(rows[3], " "))
	assert.Equal(t, " ╰──────────────── 1–3 of 12 ─╯", strings.TrimRight(rows[5], " "))
	assert.Equal(t, pal.Theme.Color(theme.BorderFocus), cv.StyleAt(1, 1).FG, "a focused border")
	assert.Equal(t, pal.Theme.Color(theme.Accent), cv.StyleAt(5, 1).FG, "a focused title")

	blurred := *pal
	blurred.Blurred = true

	DrawPanel(cv, &area, &spec, &blurred)
	assert.Equal(t, pal.Theme.Color(theme.Border), cv.StyleAt(1, 1).FG, "a blurred border")
	assert.Equal(t, pal.Theme.Color(theme.TextMuted), cv.StyleAt(5, 1).FG, "a blurred title")
}

// TestDrawPanelPicked covers the count of the rows the user picked, after the count and a dot in
// the accent, and the toolbar that moves past it.
func TestDrawPanelPicked(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 3}
	spec := Panel{
		Title: "Tracks", Count: "8", Picked: "4 selected", Footer: "", Background: theme.Background,
		Toolbar: nil, Menus: nil, CountCells: 0, Dashes: 0, Focused: true,
	}

	cv := canvas.New(40, 3, pal.Base)
	DrawPanel(cv, &area, &spec, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "╭─ Tracks 8 · 4 selected ──────────────╮", rows[0])
	assert.Equal(t, pal.Theme.Color(theme.TextMuted), cv.StyleAt(12, 0).FG, "a muted dot")
	assert.Equal(t, pal.Theme.Color(theme.Accent), cv.StyleAt(14, 0).FG, "the picked count in the accent")
	assert.Equal(t, 26, toolbarCol(&area, &spec), "a toolbar starts past the picked count")
}

// TestPanelMenus covers the menus at the right of the top border, which end three cells from the
// right edge. It also covers the cells they take.
func TestPanelMenus(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 3}
	menus := []Segment{{Style: pal.Text, Text: "Local ▾"}, {Style: pal.Text, Text: Separator}, {Style: pal.Text, Text: "Year ▾"}}
	spec := Panel{
		Title: "Albums", Count: "", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: menus,
		CountCells: 0, Dashes: 0, Focused: false,
	}

	require.Equal(t, 16, MenusWidth(menus))
	assert.Equal(t, 40-3-16, MenusCol(&area, menus))

	cv := canvas.New(40, 3, pal.Base)
	DrawPanel(cv, &area, &spec, pal)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	assert.True(t, strings.HasSuffix(top, " Local ▾ · Year ▾ ─╮"), top)
}

// TestMenusFit covers menus fitting the top border after the title and the count, or the
// toolbar, with a cell of the rule between, and menus a cell too wide for it.
func TestMenusFit(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 3}
	spec := Panel{
		Title: "Artists", Count: "336", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
		CountCells: 0, Dashes: 0, Focused: false,
	}

	// "╭─ Artists 336 " takes 15 cells, a rule cell and a space follow, and the menus end 3 cells
	// from the right edge, which leaves them 20 cells.
	spec.Menus = []Segment{{Style: pal.Text, Text: strings.Repeat("x", 20)}}
	require.True(t, MenusFit(&area, &spec))

	cv := canvas.New(40, 3, pal.Base)
	DrawPanel(cv, &area, &spec, pal)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	assert.Equal(t, "╭─ Artists 336 ─ "+strings.Repeat("x", 20)+" ─╮", top)

	spec.Menus = []Segment{{Style: pal.Text, Text: strings.Repeat("x", 21)}}
	assert.False(t, MenusFit(&area, &spec), "no cell of the rule is left")

	// The toolbar starts after a space and ends with one, at cell 25, which leaves the menus 10
	// cells.
	spec.Toolbar = []Segment{{Style: pal.Text, Text: " ≡ List "}}
	spec.Menus = []Segment{{Style: pal.Text, Text: strings.Repeat("x", 10)}}
	assert.True(t, MenusFit(&area, &spec), "the menus fit after the toolbar")

	spec.Menus = []Segment{{Style: pal.Text, Text: strings.Repeat("x", 11)}}
	assert.False(t, MenusFit(&area, &spec), "the menus would reach the toolbar")
}

// TestDrawRoundBox covers a box's corners and sides, the rules along its top and bottom, and the
// fill inside it.
func TestDrawRoundBox(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(6, 4, pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 6, Height: 4}

	DrawRoundBox(cv, &box, pal.Border, pal.Cursor)

	assert.Equal(t, "╭────╮\n│    │\n│    │\n╰────╯", cv.Plain())
	assert.Equal(t, pal.Cursor, cv.StyleAt(2, 1), "the inside takes the fill")
	assert.Equal(t, pal.Border, cv.StyleAt(0, 1), "the sides take the edge")
}

// TestDrawRule covers a rule of a set length, which leaves the cells past its end alone.
func TestDrawRule(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(6, 1, pal.Base)

	DrawRule(cv, 1, 0, 3, pal.Border)

	assert.Equal(t, " ───", strings.TrimRight(cv.Plain(), " "))
	assert.Equal(t, pal.Border, cv.StyleAt(1, 0))
}

// TestFirstFit covers the first text that leaves a cell to spare, and the last text when none
// fits.
func TestFirstFit(t *testing.T) {
	t.Parallel()

	texts := []string{"1:12:04 listening", "1:12:04", "1:12"}

	assert.Equal(t, "1:12:04 listening", FirstFit(texts, 18))
	assert.Equal(t, "1:12:04", FirstFit(texts, 17), "the text must leave a cell")
	assert.Equal(t, "1:12", FirstFit(texts, 0), "the last text when none fits")
}

// TestDrawRightAligned covers segments ending before the column given, with the gap between
// them. It also covers the first column of each.
func TestDrawRightAligned(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 1, pal.Base)

	cols := DrawRightAligned(cv, 18, 0, PillGap, []Segment{
		{Style: pal.Text, Text: " Auto "}, {Style: pal.Text, Text: " Dark "},
	})

	assert.Equal(t, []int{5, 12}, cols)
	assert.Equal(t, "      Auto   Dark   ", strings.Split(cv.Plain(), "\n")[0])
}

// TestInside covers the inside of a panel's border: one cell in from each edge, as DrawPanel
// returns it.
func TestInside(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 24, Row: 1, Width: 96, Height: 28}
	assert.Equal(t, layout.Rect{Col: 25, Row: 2, Width: 94, Height: 26}, Inside(&area))
}
