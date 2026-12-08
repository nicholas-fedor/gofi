// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"slices"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Input is a one-line text input of a flow dialog: its text, the cursor in it, and whether
// it masks what it holds, as a password field does. It never logs or formats its text. It
// overwrites the text it drops, so a password typed into it does not linger in memory it gave
// up.
//
// Keep an Input in place and reach it through a pointer. A copy shares the original's text, so
// typing into one can wipe the other's. go vet reports a copy.
type Input struct {
	// _ makes go vet's copylocks check report a copy of the field.
	_ noCopy
	// runes holds the text.
	runes []rune
	// cursor is where the next character goes, from 0 before the first rune to len(runes) after
	// the last.
	cursor int
	// masked reports whether the field shows a bullet for each character.
	masked bool
}

// noCopy marks a type that must not be copied once in use, through the Lock and Unlock methods
// go vet's copylocks check looks for.
type noCopy struct{}

// growth is how many times the text a field's array grows to hold.
const growth = 2

// NewInput returns a field holding text, with the cursor after it.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - Input: the field.
func NewInput(text string) Input {
	runes := []rune(text)

	return Input{runes: runes, cursor: len(runes), masked: false}
}

// NewMaskedInput returns an empty field that shows a bullet for each character typed.
//
// Returns:
//   - Input: the field.
func NewMaskedInput() Input {
	return Input{runes: nil, cursor: 0, masked: true}
}

// CursorKey moves the cursor for one key press. Left and right move it by a character. Home and
// end, or ctrl+a and ctrl+e, move it to either end.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key moves the cursor.
func (f *Input) CursorKey(key string) bool {
	switch key {
	case keymap.Left:
		f.cursor = max(f.cursor-1, 0)
	case keymap.Right:
		f.cursor = min(f.cursor+1, len(f.runes))
	case keymap.Home, keymap.StartOfLine:
		f.cursor = 0
	case keymap.End, keymap.EndOfLine:
		f.cursor = len(f.runes)
	default:
		return false
	}

	return true
}

// Edit changes the text for one key press:
//   - backspace and delete remove a character.
//   - ctrl+u removes everything before the cursor.
//   - a key that types text inserts it.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - bool: whether the text changed.
func (f *Input) Edit(key, text string) bool {
	before := len(f.runes)

	switch key {
	case keymap.Backspace:
		if f.cursor > 0 {
			f.cursor--

			f.runes = slices.Delete(f.runes, f.cursor, f.cursor+1)
		}
	case keymap.Delete:
		if f.cursor < len(f.runes) {
			f.runes = slices.Delete(f.runes, f.cursor, f.cursor+1)
		}
	case keymap.ClearLine:
		f.runes, f.cursor = slices.Delete(f.runes, 0, f.cursor), 0
	case keymap.Space:
		f.Insert(" ")
	default:
		f.Insert(text)
	}

	return len(f.runes) != before
}

// Empty reports whether the field's text is empty or all spaces.
//
// Returns:
//   - bool: whether the field is empty.
func (f *Input) Empty() bool {
	return strings.TrimSpace(string(f.runes)) == ""
}

// Insert puts text at the cursor and moves the cursor after it. Control characters, such as
// the line breaks of pasted text, become spaces. The field is one line.
//
// Parameters:
//   - text: the text, typed or pasted.
func (f *Input) Insert(text string) {
	added := []rune(OneLine(text))
	if len(added) == 0 {
		return
	}

	// The text moves to a larger array by hand, which lets the array it leaves be overwritten.
	if len(f.runes)+len(added) > cap(f.runes) {
		grown := make([]rune, len(f.runes), growth*(len(f.runes)+len(added)))
		copy(grown, f.runes)
		clear(f.runes)

		f.runes = grown
	}

	f.runes = slices.Insert(f.runes, f.cursor, added...)

	f.cursor += len(added)
}

// Shown returns the field's text as it is drawn: the text, or a bullet for each character of a
// masked field, split at the cursor.
//
// Returns:
//   - before: the text before the cursor.
//   - after: the text from the cursor on.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f *Input) Shown() (before, after string) {
	if f.masked {
		return strings.Repeat(style.GlyphMask, f.cursor), strings.Repeat(style.GlyphMask, len(f.runes)-f.cursor)
	}

	return string(f.runes[:f.cursor]), string(f.runes[f.cursor:])
}

// Text returns the field's text without the spaces around it.
//
// Returns:
//   - string: the text.
func (f *Input) Text() string {
	return strings.TrimSpace(string(f.runes))
}

// Wipe overwrites the text and empties the field.
func (f *Input) Wipe() {
	clear(f.runes)

	f.runes, f.cursor = nil, 0
}

// Lock does nothing. It marks a noCopy for go vet.
func (*noCopy) Lock() {}

// Unlock does nothing. It marks a noCopy for go vet.
func (*noCopy) Unlock() {}

// drawInput draws a text field without focus on the input fill, its text one cell in. Text
// too long for the fill shows its end.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field.
//   - pal: the styles to draw with.
func drawInput(cv *canvas.Canvas, place *layout.Rect, field *Input, pal *style.Palette) {
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.Col, place.Row, place.Width, 1, fill)

	before, after := field.Shown()
	room := place.Width - TextInset

	cv.Text(place.Col+TextInset, place.Row, canvas.FitTail(before+after, room), fill, room)
}

// DrawFocusedInput draws the text field in focus on the input fill: its text one cell in with
// the caret at the cursor, and the line under it in the focus color on the row below. Text too
// long for the fill shows what ends at the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the fill's row, first column and width.
//   - field: the field.
//   - pal: the styles to draw with.
func DrawFocusedInput(cv *canvas.Canvas, place *layout.Rect, field *Input, pal *style.Palette) {
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)
	cv.Fill(place.Col, place.Row, place.Width, 1, fill)

	before, after := field.Shown()
	room := place.Width - TextInset - style.CaretCells

	if canvas.Width(before)+canvas.Width(after) > room {
		before, after = canvas.FitTail(before, room), ""
	}

	col := place.Col + TextInset

	col += cv.Text(col, place.Row, before, fill, -1)

	cv.Text(col, place.Row, style.GlyphCaret, pal.Style(theme.Accent, theme.SurfaceAlt, false), style.CaretCells)
	cv.Text(col+style.CaretCells, place.Row, after, fill, max(place.Col+place.Width-col-style.CaretCells, 0))

	line := pal.Style(theme.BorderFocus, theme.Surface, false)
	for i := range place.Width {
		cv.Text(place.Col+i, place.Row+1, style.GlyphUnderline, line, 1)
	}
}

// OneLine turns the line breaks and other control characters of text into spaces, so pasted
// text stays on the one line of an input.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text with each control character replaced by a space.
func OneLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, text)
}
