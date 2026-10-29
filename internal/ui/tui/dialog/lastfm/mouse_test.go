// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers three clicks:
//   - a click on a field focuses it.
//   - a click on a button presses it.
//   - a click out of the focus order does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))

	_, closed := d.Click(secretControl)
	assert.False(t, closed)
	assert.Equal(t, secretControl, d.focus.At)

	_, closed = d.Click(formControls)
	assert.False(t, closed)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)
}
