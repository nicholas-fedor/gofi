// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toolchain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCompareVersions covers comparing dotted versions number by number.
func TestCompareVersions(t *testing.T) {
	t.Parallel()

	// cases lists two versions with how the first compares to the second.
	cases := []struct {
		left, right string
		sign        int
	}{
		{left: "2.9.7", right: "2.3.0", sign: 1},
		{left: "22.0.0", right: "22.0.0", sign: 0},
		{left: "20.11.0", right: "22.0.0", sign: -1},
		{left: "1.3.14", right: "1.3.9", sign: 1},
		{left: "1.2", right: "1.2.0", sign: 0},
		{left: "2.3.0-rc1", right: "2.3.0", sign: 0},
	}

	for _, tc := range cases {
		got := compareVersions(tc.left, tc.right)

		switch {
		case tc.sign > 0:
			assert.Positive(t, got, "%s > %s", tc.left, tc.right)
		case tc.sign < 0:
			assert.Negative(t, got, "%s < %s", tc.left, tc.right)
		default:
			assert.Zero(t, got, "%s = %s", tc.left, tc.right)
		}
	}
}
