// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestSourcesFocused covers the focused source and the list:
//   - the cursor is kept on the list as sources leave it.
//   - an empty list has no focused source.
//   - the sources the cards show.
func TestSourcesFocused(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))
	s.cursor = 9

	src, ok := s.FocusedSource()
	require.True(t, ok)
	assert.Equal(t, designtest.PlexKey, src.Key)
	assert.Equal(t, 3, s.cursor)

	empty := testState(t, nil)
	empty.cursor = 2

	_, ok = empty.FocusedSource()
	assert.False(t, ok)
	assert.Zero(t, empty.cursor)

	_, ok = s.Focused()
	assert.False(t, ok, "no card is a row the shared keys act on")
	assert.Empty(t, s.Marked(nil), "the view shows no favorite's mark")
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
	assert.Equal(t, []string{Title}, s.Crumbs())
	assert.False(t, s.Typing())

	for _, key := range []string{keymap.Test, keymap.InSearch, keymap.Remove, "enter"} {
		cmd, taken := empty.Key(key, "")
		assert.True(t, taken)
		assert.Nil(t, cmd, "%s does nothing without sources", key)
	}

	assert.Empty(t, empty.removing)

	assert.Len(t, s.Sources(), 4)
	assert.Equal(t, 3, s.Cursor())
}

// TestServer covers the address and user of a server's account as the board's admin reads them,
// and blanks for a key the details do not hold.
func TestServer(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	assert.Equal(t, Server{URL: "https://jellyfin.home.lan", User: "nick", Method: ""}, s.Server(designtest.JellyfinKey))
	assert.Equal(t, Server{URL: "", User: "", Method: ""}, s.Server("nowhere:1"))
}
