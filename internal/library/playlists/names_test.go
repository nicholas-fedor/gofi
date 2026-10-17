// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClean covers joining a name's words by single spaces, as the CLI joins them.
func TestClean(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Road Trip", Clean("  Road \t Trip\n"))
	assert.Empty(t, Clean(" \t "))
}

// TestCheckName covers the names a playlist may take and the ones refused: empty, overlong, or
// with control characters.
func TestCheckName(t *testing.T) {
	t.Parallel()

	// tests lists each name and whether it is refused.
	tests := []struct {
		// name is the cleaned name.
		name string
		// bad reports whether it is refused.
		bad bool
	}{
		{name: "Road Trip", bad: false},
		{name: "Mötley Crüe 🎸", bad: false},
		{name: strings.Repeat("é", maxName), bad: false},
		{name: strings.Repeat("é", maxName+1), bad: true},
		{name: "", bad: true},
		{name: "bell\a", bad: true},
		{name: "bad \xff", bad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := checkName(tt.name)
			if tt.bad {
				require.ErrorIs(t, err, ErrBadName)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestFoldKey covers the key two names share when they differ only in case, beyond ASCII: the
// same pairs [strings.EqualFold] matches share a key, and different names do not.
func TestFoldKey(t *testing.T) {
	t.Parallel()

	for _, pair := range [][2]string{
		{"Road Trip", "ROAD TRIP"},
		{"Mötley", "MÖTLEY"},
		{"Ωmega", "ωMEGA"},
		{"\u212a", "k"}, // The Kelvin sign.
	} {
		require.True(t, strings.EqualFold(pair[0], pair[1]))
		assert.Equal(t, foldKey(pair[0]), foldKey(pair[1]), "%+v", pair)
	}

	assert.NotEqual(t, foldKey("Mötley"), foldKey("Motley"))
}
