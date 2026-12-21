// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRemoveArgs covers reading playlist remove's command line:
//   - a name of several words and then positions.
//   - a quoted name that ends in a number.
//   - an unquoted name that ends in a number, which reads its number as a position.
//   - a line that lacks a name or a position, or has a position below 1, which is refused.
func TestRemoveArgs(t *testing.T) {
	t.Parallel()

	// tests lists each command line and what it reads.
	tests := []struct {
		// name names the case.
		name string
		// args is the command line after remove.
		args []string
		// want is the playlist's name.
		want string
		// positions are what the arguments select, or nil for a refusal.
		positions []int
		// bad reports whether the line is refused.
		bad bool
	}{
		{name: "words", args: []string{"Road", "Trip", "3", "5"}, want: "Road Trip", positions: []int{3, 5}},
		{name: "quoted number", args: []string{"Top 40", "1"}, want: "Top 40", positions: []int{1}},
		{name: "unquoted number", args: []string{"Top", "40", "1"}, want: "Top", positions: []int{40, 1}},
		{name: "no name", args: []string{"3", "5"}, bad: true},
		{name: "no position", args: []string{"Road", "Trip"}, bad: true},
		{name: "zero", args: []string{"Mix", "0"}, bad: true},
		{name: "negative", args: []string{"Mix", "-2"}, bad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			name, positions, err := removeArgs(tt.args)
			if tt.bad {
				require.ErrorIs(t, err, errBadArgs)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, name)
			assert.Equal(t, tt.positions, positions)
		})
	}
}

// TestMoveArgs covers reading playlist move's command line. It has a name of several words, which
// may end in a number, and then the two positions. It refuses a line with no name or a position
// that is not a whole number from 1.
func TestMoveArgs(t *testing.T) {
	t.Parallel()

	name, from, to, err := moveArgs([]string{"Top", "40", "7", "1"})
	require.NoError(t, err)
	assert.Equal(t, "Top 40", name)
	assert.Equal(t, 7, from)
	assert.Equal(t, 1, to)

	for _, args := range [][]string{{"7", "1"}, {"Mix", "x", "1"}, {"Mix", "1", "0"}} {
		_, _, _, err = moveArgs(args)
		require.ErrorIs(t, err, errBadArgs, "%v", args)
	}
}
