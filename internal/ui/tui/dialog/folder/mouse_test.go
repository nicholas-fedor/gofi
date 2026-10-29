// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers clicks out of the focus order, which do nothing. It also covers Cancel
// closing the dialog and the field taking the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Click(-1)
	assert.False(t, closed)

	_, closed = d.Click(Controls)
	assert.False(t, closed)

	_, closed = d.Click(CancelControl)
	assert.True(t, closed)

	_, closed = d.Click(FieldControl)
	assert.False(t, closed)
	assert.Equal(t, FieldControl, d.Focus())
}
