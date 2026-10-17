// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestTextFieldEdits covers typing, pasting and deleting at the cursor, which the arrows,
// home and end move, and the keys that change nothing.
func TestTextFieldEdits(t *testing.T) {
	t.Parallel()

	field := NewInput("music")
	assert.True(t, field.Edit("x", "x"))
	assert.Equal(t, "musicx", field.Text())

	require.True(t, field.CursorKey(keymap.Home))
	assert.True(t, field.Edit("space", ""))
	assert.Equal(t, " musicx", string(field.runes))
	assert.Equal(t, "musicx", field.Text(), "text drops the spaces around it")

	require.True(t, field.CursorKey(keymap.End))
	require.True(t, field.CursorKey(keymap.Left))
	assert.True(t, field.Edit(keymap.Backspace, ""))
	assert.Equal(t, " musix", string(field.runes))
	assert.True(t, field.Edit(keymap.Delete, ""))
	assert.Equal(t, " musi", string(field.runes))
	assert.False(t, field.Edit(keymap.Delete, ""), "nothing is under a cursor at the end")

	field.Insert("a\nb")
	assert.Equal(t, " musia b", string(field.runes), "a pasted line break becomes a space")

	require.True(t, field.CursorKey("ctrl+a"))
	assert.False(t, field.Edit(keymap.Backspace, ""), "nothing is before a cursor at the start")
	require.True(t, field.CursorKey("ctrl+e"))
	assert.True(t, field.Edit(keymap.ClearLine, ""))
	assert.True(t, field.Empty())

	require.True(t, field.CursorKey(keymap.Right))
	assert.Zero(t, field.cursor, "the cursor stays in the text")
	assert.False(t, field.CursorKey("x"))
	assert.False(t, field.Edit("f1", ""), "a key that types nothing changes nothing")
}

// TestMaskedField covers a password field: it shows a bullet for each character, split at the
// cursor, hands its text over as a secret that formats redacted, and wipe overwrites the text it
// held, including the array it outgrew.
func TestMaskedField(t *testing.T) {
	t.Parallel()

	field := NewMaskedInput()
	field.Insert("pa")

	outgrown := field.runes[:cap(field.runes)]

	field.Insert("ssword")
	field.CursorKey(keymap.Left)

	before, after := field.Shown()
	assert.Equal(t, "•••••••", before)
	assert.Equal(t, "•", after)

	secret := field.Secret()
	assert.Equal(t, "password", secret.Reveal())
	assert.Equal(t, secrets.Redacted, fmt.Sprintf("%v", secret))

	held := field.runes

	field.Wipe()
	assert.True(t, field.Empty())
	assert.Zero(t, field.cursor)
	assert.Equal(t, make([]rune, len(held)), held, "wipe overwrites the text")
	assert.Equal(t, make([]rune, len(outgrown)), outgrown, "a larger array leaves the old one overwritten")
}

// TestDrawFields covers a field without focus showing the end of text too long for its fill,
// and the field in focus showing the caret at its cursor with its line on the row below, and
// the text that ends at the cursor when it is too long.
func TestDrawFields(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(12, 2, pal.Base)
	place := layout.Rect{Col: 0, Row: 0, Width: 12, Height: 1}

	long := NewInput("https://music.home.lan")
	drawInput(cv, &place, &long, pal)
	assert.Equal(t, []string{" …c.home.lan", "            "}, strings.Split(cv.Plain(), "\n"))

	cv = canvas.New(12, 2, pal.Base)
	short := NewInput("nick")
	short.CursorKey(keymap.Left)
	DrawFocusedInput(cv, &place, &short, pal)
	assert.Equal(t, " nic▏k      \n▔▔▔▔▔▔▔▔▔▔▔▔", cv.Plain())

	cv = canvas.New(12, 2, pal.Base)
	DrawFocusedInput(cv, &place, &long, pal)
	assert.Equal(t, " ….home.lan▏", strings.Split(cv.Plain(), "\n")[0])
}

// TestOneLine covers line breaks, tabs and other control characters becoming spaces, with the
// rest of the text kept as it is.
func TestOneLine(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "line one line two", OneLine("line one\nline two"))
	assert.Equal(t, "a b c", OneLine("a\tb\x00c"))
	assert.Equal(t, "Café ♪", OneLine("Café ♪"))
}
