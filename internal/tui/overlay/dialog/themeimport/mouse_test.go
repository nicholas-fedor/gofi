// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDialogClick covers four clicks:
//   - a click on the field focuses it.
//   - a click on Cancel closes the dialog.
//   - a click on Import & apply keeps the theme.
//   - a click past the controls does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := board(t)
	d.focus.At = cancelControl

	cmd, closed := d.Click(fileControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, fileControl, d.focus.At)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)

	cmd, closed = d.Click(importControl)
	assert.False(t, closed)
	require.NotNil(t, cmd)

	cmd, closed = d.Click(controls)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}
