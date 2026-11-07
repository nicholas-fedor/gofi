// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestSourcesKeyMoves covers the list keys moving the focus between the cards and staying on
// the list at either end. Keys the view does not use are left to the caller.
func TestSourcesKeyMoves(t *testing.T) {
	t.Parallel()

	// tests lists each run of keys with the card it focuses.
	tests := []struct {
		// name names the case.
		name string
		// keys are the keys pressed, in order.
		keys []string
		// want is the focused card.
		want int
	}{
		{name: "down", keys: []string{"j", "down"}, want: 2},
		{name: "up stops at the top", keys: []string{"j", "k", "up"}, want: 0},
		{name: "end", keys: []string{"G"}, want: 3},
		{name: "past the end", keys: []string{"end", "j", "pgdown"}, want: 3},
		{name: "home", keys: []string{"G", "g"}, want: 0},
		{name: "page up", keys: []string{"G", "pgup"}, want: 0},
		{name: "home key", keys: []string{"G", "home"}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

			for _, key := range tt.keys {
				cmd, ok := s.Key(key, "")
				require.True(t, ok)
				assert.Nil(t, cmd)
			}

			assert.Equal(t, tt.want, s.cursor)
		})
	}

	s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key("q", "")
	assert.False(t, ok, "q is the caller's")
	assert.Nil(t, cmd)
}

// TestSourcesKeyAdd covers n opening the add source menu, from any card, which then takes the
// keys: enter asks for the add flow of the kind under its cursor.
func TestSourcesKeyAdd(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Key(keymap.New, "")
	require.True(t, ok)
	assert.Nil(t, cmd)
	require.True(t, s.MenuOpen())
	assert.True(t, s.Menu())

	cmd, ok = s.Key(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, view.AddSourceMsg{Kind: boardKinds()[0].Name}, cmd())
}

// TestHelp covers the SOURCES group the help overlay names: the view keys in the order of the
// panel's key line, each standing for its own key press.
func TestHelp(t *testing.T) {
	t.Parallel()

	group := Help()

	assert.Equal(t, helpTitle, group.Title)
	assert.Equal(t, []help.Entry{
		{Caps: "n", Text: "add", Keys: []string{"n"}},
		{Caps: "e", Text: "edit", Keys: []string{"e"}},
		{Caps: "t", Text: "test", Keys: []string{"t"}},
		{Caps: "i", Text: "in search", Keys: []string{"i"}},
		{Caps: "x", Text: "remove", Keys: []string{"x"}},
	}, group.Entries)
}
