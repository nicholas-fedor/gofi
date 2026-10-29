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
	d.focus.At = CancelControl

	cmd, closed := d.Click(FileControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, FileControl, d.Focus())

	_, closed = d.Click(CancelControl)
	assert.True(t, closed)

	cmd, closed = d.Click(ImportControl)
	assert.False(t, closed)
	require.NotNil(t, cmd)

	cmd, closed = d.Click(Controls)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}
