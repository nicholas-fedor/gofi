// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestDialogClick covers clicks on Add Navidrome / Subsonic: a click on a field focuses it, a
// click on Test tests the login, a place past the controls clicks nothing, and Cancel closes the
// dialog.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := filledDialog(t, designtest.NewSubsonic())

	cmd, closed := d.Click(UserControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, UserControl, d.Focus())

	cmd, _ = d.Click(TestControl)
	require.NotNil(t, cmd)

	cmd, closed = d.Click(Controls)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a place past the controls clicks nothing")
	assert.Equal(t, TestControl, d.Focus())

	_, closed = d.Click(CancelControl)
	assert.True(t, closed)
}

// TestEditClick covers clicks on the Edit dialog: a click on a field focuses it, a click on
// Cancel closes the dialog, and a click outside the controls changes nothing.
func TestEditClick(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)

	cmd, closed := d.Click(editUserControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Same(t, &d.user, d.field())

	_, closed = d.Click(editControls)
	assert.False(t, closed)
	assert.Same(t, &d.user, d.field())

	_, closed = d.Click(editCancelControl)
	assert.True(t, closed)
}
