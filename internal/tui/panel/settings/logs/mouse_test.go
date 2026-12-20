// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestClick covers the clicks: a pill chooses its filter, an entry takes the cursor, and any other
// zone is not the section's. The wheel leaves the cursor where it is.
func TestClick(t *testing.T) {
	t.Parallel()

	s, _ := opened()

	assert.True(t, s.Click(RowZone{At: 2}))
	assert.Equal(t, 2, s.list.Cursor)

	s.Scroll(keymap.Up)
	assert.Equal(t, 2, s.list.Cursor)

	assert.True(t, s.Click(FilterZone{Filter: FilterErrors}))
	assert.Equal(t, []string{"failed"}, messages(s))

	assert.False(t, s.Click("other"))
}
