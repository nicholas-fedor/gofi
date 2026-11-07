// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers clicks on the buttons:
//   - the action takes it and closes the dialog.
//   - Cancel closes it.
//   - a place past the buttons clicks nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	taken := 0
	ask := confirmed(&taken)

	cmd, closed := ask.Click(ActionControl)
	assert.Nil(t, cmd)
	assert.True(t, closed)
	assert.Equal(t, 1, taken)

	_, closed = ask.Click(CancelControl)
	assert.True(t, closed)

	_, closed = ask.Click(controls)
	assert.False(t, closed)
	assert.Equal(t, 1, taken)
}
