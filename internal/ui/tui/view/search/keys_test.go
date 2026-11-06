// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestKeyTyping covers the keys while the input has focus. Every key that types edits the query,
// and space types a space. Backspace deletes the last character, and down has no row to move to.
// Esc closes the view and tells the caller.
func TestKeyTyping(t *testing.T) {
	t.Parallel()

	s := newState(t, designtest.IdleSearchMembers(t))
	openAt(s, 15)

	for _, key := range []struct{ name, text string }{
		{"q", "q"}, {keymap.Space, ""}, {"2", "2"}, {"[", "["}, {"a", "a"}, {"ctrl+r", ""}, {keymap.Left, ""},
	} {
		_, ok := s.Key(key.name, key.text)
		assert.True(t, ok, "the input takes %s", key.name)
	}

	assert.Equal(t, "q 2[a", s.query)

	_, ok := s.Key(keymap.Backspace, "")
	require.True(t, ok)
	assert.Equal(t, "q 2[", s.query)

	_, ok = s.Key(keymap.Down, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "down has no row to move to")

	closed, ok := s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Equal(t, ClosedMsg{}, run(t, closed))
	assert.False(t, s.Showing())
	assert.Empty(t, s.query, "esc ends the search")
}

// TestKeyResults covers the keys while the results have focus. The movement keys and tab move the
// cursor. Up on the first row and esc give the focus back to the input. The scope keys change the
// scope, and the keys the results leave go back to the caller.
func TestKeyResults(t *testing.T) {
	t.Parallel()

	s := boardState(t, 15)
	resumeAt(s, 15)

	_, ok := s.Key(keymap.Down, "")
	require.True(t, ok)
	assert.Equal(t, kindAlbum, s.cursor.kind)

	_, ok = s.Key("k", "")
	require.True(t, ok)
	assert.Equal(t, kindArtist, s.cursor.kind)

	_, ok = s.Key(keymap.Up, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "up on the first row goes back to the input")

	resumeAt(s, 15)
	_, ok = s.Key(keymap.NextFocus, "")
	require.True(t, ok)
	assert.Equal(t, kindArtist, s.cursor.kind, "tab finds no other group with rows")

	_, ok = s.Key(keymap.Search, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "the search key goes back to the input")

	resumeAt(s, 15)

	cmd, ok := s.Key("]", "")
	require.True(t, ok)
	assert.NotNil(t, cmd, "a scope starts its search at once")
	assert.Equal(t, "local", s.scope)

	for _, key := range []string{keymap.Favorite, keymap.AddTo, "q", "3"} {
		_, ok = s.Key(key, "")
		assert.False(t, ok, "the results leave %s", key)
	}
}

// TestKeyActs covers enter and a on the results, which act on the result under the cursor.
func TestKeyActs(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	resumeAt(s, 30)

	enter, ok := s.Key(keymap.Enter, "")
	require.True(t, ok)
	assert.IsType(t, view.OpenArtistMsg{}, run(t, enter))

	add, ok := s.Key("a", "a")
	require.True(t, ok)
	assert.Nil(t, add, "an artist adds nothing")
}

// TestPaste covers a paste typing into the query on one line while the input has focus, and
// going back to the caller while the results have it or the view does not show.
func TestPaste(t *testing.T) {
	t.Parallel()

	s := newState(t, designtest.IdleSearchMembers(t))

	_, ok := s.Paste("boards")
	assert.False(t, ok, "a closed view takes no paste")

	openAt(s, 15)

	cmd, ok := s.Paste("boards\nof\tcanada")
	require.True(t, ok)
	assert.NotNil(t, cmd, "the paste starts the debounce")
	assert.Equal(t, "boards of canada", s.query)

	resumeAt(s, 15)

	_, ok = s.Paste("x")
	assert.False(t, ok, "the results take no paste")
}
