// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestTextFieldEdits covers typing, pasting and deleting at the cursor, which the arrows,
// home and end move, and the keys that change nothing.
func TestTextFieldEdits(t *testing.T) {
	t.Parallel()

	field := newTextField("music")
	assert.True(t, field.edit("x", "x"))
	assert.Equal(t, "musicx", field.text())

	require.True(t, field.cursorKey(homeKey))
	assert.True(t, field.edit("space", ""))
	assert.Equal(t, " musicx", string(field.runes))
	assert.Equal(t, "musicx", field.text(), "text drops the spaces around it")

	require.True(t, field.cursorKey(endKey))
	require.True(t, field.cursorKey(keymap.Left))
	assert.True(t, field.edit(backspaceKey, ""))
	assert.Equal(t, " musix", string(field.runes))
	assert.True(t, field.edit(deleteKey, ""))
	assert.Equal(t, " musi", string(field.runes))
	assert.False(t, field.edit(deleteKey, ""), "nothing is under a cursor at the end")

	field.insert("a\nb")
	assert.Equal(t, " musia b", string(field.runes), "a pasted line break becomes a space")

	require.True(t, field.cursorKey("ctrl+a"))
	assert.False(t, field.edit(backspaceKey, ""), "nothing is before a cursor at the start")
	require.True(t, field.cursorKey("ctrl+e"))
	assert.True(t, field.edit(clearKey, ""))
	assert.True(t, field.empty())

	require.True(t, field.cursorKey(keymap.Right))
	assert.Zero(t, field.cursor, "the cursor stays in the text")
	assert.False(t, field.cursorKey("x"))
	assert.False(t, field.edit("f1", ""), "a key that types nothing changes nothing")
}

// TestMaskedField covers a password field: it shows a bullet for each character, split at the
// cursor, hands its text over as a secret that formats redacted, and wipe overwrites the text it
// held, including the array it outgrew.
func TestMaskedField(t *testing.T) {
	t.Parallel()

	field := newMaskedField()
	field.insert("pa")

	outgrown := field.runes[:cap(field.runes)]

	field.insert("ssword")
	field.cursorKey(keymap.Left)

	before, after := field.shown()
	assert.Equal(t, "•••••••", before)
	assert.Equal(t, "•", after)

	secret := field.secret()
	assert.Equal(t, "password", secret.Reveal())
	assert.Equal(t, secrets.Redacted, fmt.Sprintf("%v", secret))

	held := field.runes

	field.wipe()
	assert.True(t, field.empty())
	assert.Zero(t, field.cursor)
	assert.Equal(t, make([]rune, len(held)), held, "wipe overwrites the text")
	assert.Equal(t, make([]rune, len(outgrown)), outgrown, "a larger array leaves the old one overwritten")
}

// TestFocusRing covers tab and down moving to the next control, shift+tab and up to the one
// before, both wrapping round, and other keys moving nothing.
func TestFocusRing(t *testing.T) {
	t.Parallel()

	ring := focusRing{at: 0, count: 3}

	require.True(t, ring.move(keymap.PrevFocus))
	assert.Equal(t, 2, ring.at)
	require.True(t, ring.move(keymap.NextFocus))
	assert.Zero(t, ring.at)
	require.True(t, ring.move(keymap.Down))
	require.True(t, ring.move(keymap.Down))
	require.True(t, ring.move(keymap.Up))
	assert.Equal(t, 1, ring.at)
	assert.False(t, ring.move(keymap.Enter))
}
