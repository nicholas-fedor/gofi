// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDialogClick covers a click on the field focusing it, on Cancel closing the dialog,
// on Import & apply keeping the theme, and past the controls doing nothing.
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
