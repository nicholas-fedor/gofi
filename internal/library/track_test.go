// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestLeadingNumber covers leadingNumber on track and disc tag values, including
// "n/total" forms, padding, negative numbers, and non-string values.
func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	// tests maps each raw tag value to the number leadingNumber should return.
	tests := map[any]int{
		"3":       3,
		"3/11":    3,
		" 07 / 9": 7,
		"/11":     0,
		"x":       0,
		"-2":      0,
		5:         0,
		nil:       0,
	}

	for raw, want := range tests {
		assert.Equal(t, want, leadingNumber(raw), "%v", raw)
	}
}
