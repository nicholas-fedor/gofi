// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fieldTag is the tag the tests give a field.
type fieldTag struct {
	// index is the field's place in the focus order.
	index int
}

// TestFormHeight covers the height of a form dialog, seventeen rows for three fields.
func TestFormHeight(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 17, Height(3))
	assert.Equal(t, 14, Height(2))
}

// TestFormGaps covers the blank rows of a form, in the order a short area leaves them out. First
// are the two between the status line and the buttons, then the one below the top border, and then
// the one below the buttons.
func TestFormGaps(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []int{13, 1, 12, 15}, Gaps(3))
}

// TestDraw covers a form:
//   - its fields below their labels, with a caret and a line in the one in focus.
//   - the status line under the fields.
//   - the buttons on the row below.
//   - each field taking the clicks on its label and its fill.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, Height(2), pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	url, user := NewInput("https://music"), NewInput("nick")

	Draw(cv, &box, []Field{
		{Tag: fieldTag{index: 0}, Input: &url, Label: "Server URL", Focused: false},
		{Tag: fieldTag{index: 1}, Input: &user, Label: "Username", Focused: true},
	}, &Status{Text: "Connected", Tone: ToneDone}, []Button{{Tag: nil, Label: "Test", Kind: ButtonSecondary, Focused: false}},
		[]Button{{Tag: nil, Label: "Add", Kind: ButtonPrimary, Focused: false}}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "   Server URL                 ", rows[2])
	assert.Equal(t, "    https://music             ", rows[3])
	assert.Equal(t, "   Username                   ", rows[5])
	assert.Equal(t, "    nick                      ", rows[6])
	assert.Equal(t, "   ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔   ", rows[7])
	assert.Equal(t, "   ✓ Connected                ", rows[8])
	assert.Equal(t, "    Test               Add    ", rows[11])
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Surface, false), cv.StyleAt(3, 2), "the label is muted")

	caret, ok := cv.Caret()
	require.True(t, ok)
	assert.Equal(t, canvas.Caret{Col: 8, Row: 6}, caret, "the field in focus holds the caret after nick")

	label, ok := cv.Zones().At(4, 2)
	require.True(t, ok)
	assert.Equal(t, fieldTag{index: 0}, label.Tag, "a click on the label focuses the field")

	fill, ok := cv.Zones().At(20, 6)
	require.True(t, ok)
	assert.Equal(t, fieldTag{index: 1}, fill.Tag, "a click on the fill focuses the field")
}

// TestDrawBlankRoom covers a field without an input, which leaves its room blank. The status line
// and the buttons stay where a box sized for that many fields puts them.
func TestDrawBlankRoom(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, Height(2), pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	url := NewInput("https://music")

	Draw(cv, &box, []Field{
		{Tag: fieldTag{index: 0}, Input: &url, Label: "Server URL", Focused: false},
		{Tag: nil, Input: nil, Label: "", Focused: false},
	}, &Status{Text: "Connected", Tone: ToneDone}, nil,
		[]Button{{Tag: nil, Label: "Add", Kind: ButtonPrimary, Focused: false}}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "    https://music             ", rows[3])

	for _, row := range rows[4:8] {
		assert.Equal(t, strings.Repeat(" ", 30), row, "the room is blank")
	}

	assert.Equal(t, "   ✓ Connected                ", rows[8])
	assert.Equal(t, "                       Add    ", rows[11])
}

// TestDrawLabeledField covers a field drawn at any place with its label on the row above. The
// label and the fill each take clicks, and a field without a tag takes none.
func TestDrawLabeledField(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(14, 3, pal.Base)
	name := NewInput("Den")

	DrawLabeledField(cv, &layout.Rect{Col: 1, Row: 0, Width: 12, Height: 1},
		&Field{Tag: fieldTag{index: 2}, Input: &name, Label: "Name", Focused: false}, pal)

	assert.Equal(t, " Name         \n  Den         \n              ", cv.Plain())

	for _, at := range [][2]int{{1, 0}, {5, 1}} {
		zone, ok := cv.Zones().At(at[0], at[1])
		require.True(t, ok, "%v", at)
		assert.Equal(t, fieldTag{index: 2}, zone.Tag, "%v", at)
	}

	cv = canvas.New(14, 3, pal.Base)
	DrawLabeledField(cv, &layout.Rect{Col: 1, Row: 0, Width: 12, Height: 1},
		&Field{Tag: nil, Input: &name, Label: "Name", Focused: false}, pal)
	assert.Empty(t, cv.Zones())
}

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// TestFocusRing covers the focus keys:
//   - tab and down move to the next control.
//   - shift+tab and up move to the one before.
//   - both wrap round.
//   - other keys move nothing.
func TestFocusRing(t *testing.T) {
	t.Parallel()

	ring := Focus{At: 0, Count: 3}

	require.True(t, ring.Move(keymap.PrevFocus))
	assert.Equal(t, 2, ring.At)
	require.True(t, ring.Move(keymap.NextFocus))
	assert.Zero(t, ring.At)
	require.True(t, ring.Move(keymap.Down))
	require.True(t, ring.Move(keymap.Down))
	require.True(t, ring.Move(keymap.Up))
	assert.Equal(t, 1, ring.At)
	assert.False(t, ring.Move(keymap.Enter))
}

// TestDrawPlainWarning covers the dim warning under an address field, which follows the field down
// the form and to the right of a field it shares a row with.
func TestDrawPlainWarning(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 60, Height: Height(3)}
	places := Places(&rect, []Field{
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 20, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: true},
	})

	cv := canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[0], pal)
	assert.Equal(t, plainWarningCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[Top+plainWarningRow]))

	cv = canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[1], pal)

	row := Top + Stride + plainWarningRow
	assert.Equal(t, canvas.Fit(plainWarningCopy, 20), strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]),
		"the warning fits its field's width")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(3, row))

	cv = canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[2], pal)
	line := strings.Split(cv.Plain(), "\n")[row]
	assert.Equal(t, places[1].Col+20+besideGap, places[2].Col)
	assert.Empty(t, strings.TrimSpace(line[:places[2].Col]), "the warning of a field beside another starts under it")
	assert.True(t, strings.HasPrefix(line[places[2].Col:], style.GlyphFailed))
}

// TestDrawUnchanged covers unchanged in text-dim inside an empty password field's fill, on the row
// of the field's place.
func TestDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	cv := canvas.New(30, Height(2), pal.Base)
	places := Places(&rect, []Field{
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
	})

	DrawUnchanged(cv, &places[1], pal)

	row := Top + Stride + 1
	assert.Equal(t, UnchangedCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]))
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(box.Inset+TextInset, row))
}
