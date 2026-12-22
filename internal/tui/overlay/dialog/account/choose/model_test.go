// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// errRefused is a choice the sign-in refuses.
var errRefused = errors.New("refused")

// offered returns the options of an approval that offers the servers named, and the places the
// choices recorded.
//
// Parameters:
//   - names: the servers' names.
//
// Returns:
//   - State: the options.
//   - *[]int: the places chosen, in order.
func offered(names ...string) (State, *[]int) {
	picked := &[]int{}
	state := State{pick: nil, options: nil, chosen: 0}

	state.Offer(signin.Choose{Options: names, Pick: func(at int) error {
		if at >= len(names) {
			return errRefused
		}

		*picked = append(*picked, at)

		return nil
	}})

	return state, picked
}

// TestOffer covers the options an approval offers.
//
// One is chosen at once without a list, and several are listed with the first chosen.
func TestOffer(t *testing.T) {
	t.Parallel()

	var one State

	assert.False(t, one.Offer(signin.Choose{Options: []string{"Den"}, Pick: nil}))
	assert.False(t, one.Showing())

	several, picked := offered("Den", "Attic")
	assert.True(t, several.Showing())
	assert.Equal(t, 2, several.Count())
	assert.Equal(t, 0, several.Chosen())

	require.NoError(t, several.Pick(1))
	require.ErrorIs(t, several.Pick(2), errRefused)
	assert.Equal(t, []int{1}, *picked)

	several.Clear()
	assert.False(t, several.Showing())
}

// TestKey covers the keys on the options.
//
// The focus keys choose the option they move the focus to, and the buttons choose nothing. Enter on
// an option picks it, Add source picks the option chosen, and Cancel and esc close the dialog.
func TestKey(t *testing.T) {
	t.Parallel()

	state, _ := offered("Den", "Attic")
	focus := form.Focus{At: 0, Count: state.Count() + ChoiceButtons}

	assert.Equal(t, waits, state.Key(keymap.Down, &focus))
	assert.Equal(t, 1, state.Chosen())

	assert.Equal(t, waits, state.Key(keymap.Down, &focus))
	assert.Equal(t, 1, state.Chosen(), "Cancel chooses nothing")
	assert.Equal(t, Closes, state.Key(keymap.Enter, &focus))

	assert.Equal(t, waits, state.Key(keymap.Down, &focus))
	assert.Equal(t, Picks, state.Key(keymap.Enter, &focus), "Add source picks the option chosen")

	focus.At = 0
	assert.Equal(t, Picks, state.Press(&focus))
	assert.Equal(t, 0, state.Chosen())

	assert.Equal(t, Closes, state.Key(keymap.Esc, &focus))
	assert.Equal(t, waits, state.Key("x", &focus))
}
