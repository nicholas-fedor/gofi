// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package icon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParse covers reading path data:
//   - absolute and relative moves and lines.
//   - horizontal and vertical lines.
//   - the numbers after a move drawing lines.
//   - numbers run together by their signs and dots.
//   - a close returning the pen to the contour's start for a relative move after it.
func TestParse(t *testing.T) {
	t.Parallel()

	contours, err := parse("M1 1h2v2H1zm1 0l1-1 .5.5L3 1")
	require.NoError(t, err)

	assert.Equal(t, [][]point{
		{{x: 1, y: 1}, {x: 3, y: 1}, {x: 3, y: 3}, {x: 1, y: 3}},
		{{x: 2, y: 1}, {x: 3, y: 0}, {x: 3.5, y: 0.5}, {x: 3, y: 1}},
	}, contours)

	lines, err := parse("M0 0 4 0 4 4z")
	require.NoError(t, err)
	assert.Equal(t, [][]point{{{x: 0, y: 0}, {x: 4, y: 0}, {x: 4, y: 4}}}, lines, "a move's extra numbers are lines")
}

// TestParseOutlines covers every outline reading whole, into the contours the icons are drawn
// from.
func TestParseOutlines(t *testing.T) {
	t.Parallel()

	for shape, want := range map[Shape]int{Shuffle: 3, Repeat: 2, RepeatOne: 3, Star: 1, StarOutline: 2} {
		contours, err := parse(outlines[shape])
		require.NoError(t, err)
		assert.Len(t, contours, want, "shape %d", shape)
	}
}

// TestParseRefuses covers a command the outlines do not use, a command without its numbers, and
// numbers before any command.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	for _, data := range []string{"M0 0C1 1 2 2 3 3", "M1", "H", "10 10"} {
		_, err := parse(data)
		require.ErrorIs(t, err, errBadPath, data)
	}
}
