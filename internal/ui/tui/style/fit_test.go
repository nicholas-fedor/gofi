// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestFirstFit covers the first text that leaves a cell to spare, and the last text when none
// fits.
func TestFirstFit(t *testing.T) {
	t.Parallel()

	texts := []string{"1:12:04 listening", "1:12:04", "1:12"}

	assert.Equal(t, "1:12:04 listening", FirstFit(texts, 18))
	assert.Equal(t, "1:12:04", FirstFit(texts, 17), "the text must leave a cell")
	assert.Equal(t, "1:12", FirstFit(texts, 0), "the last text when none fits")
}
