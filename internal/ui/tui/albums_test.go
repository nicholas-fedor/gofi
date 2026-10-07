// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAlbumText covers the year, length, range and thousands formatting of the Albums panel,
// including the empty and edge cases the design boards do not show.
func TestAlbumText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1998", yearText(1998))
	assert.Empty(t, yearText(0), "an unknown year shows nothing")

	assert.Equal(t, "63:23", albumLength(mmss(63, 23)))
	assert.Equal(t, "0:05", albumLength(mmss(0, 5)))

	assert.Equal(t, "1–14 of 1,284", rangeText(0, 14, 1284))
	assert.Equal(t, "1,280–1,284 of 1,284", rangeText(1279, 14, 1284), "the range stops at the last row")
	assert.Empty(t, rangeText(0, 14, 0), "an empty list has no range")

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1284: "-1,284"} {
		assert.Equal(t, want, thousands(n))
	}
}
