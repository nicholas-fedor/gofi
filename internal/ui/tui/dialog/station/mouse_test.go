// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestDialogClick covers a click on a field focusing it, one on Cancel closing the dialog, and
// one past the controls doing nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := New(deps(t, designtest.NewStations()))

	cmd, closed := d.Click(URLControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, URLControl, d.Focus())

	cmd, closed = d.Click(Fields + 2)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")

	cmd, closed = d.Click(Fields)
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")
}

// TestRemoveDialogClick covers a click on Remove removing the station and one on Cancel closing
// the dialog, both closing it, and a place past the buttons doing nothing.
func TestRemoveDialogClick(t *testing.T) {
	t.Parallel()

	station := ntsRadio()
	editor := designtest.NewStations()
	d := NewRemove(deps(t, editor), &station)

	cmd, closed := d.Click(RemoveCancelControl)
	assert.True(t, closed)
	assert.Nil(t, cmd)

	cmd, closed = d.Click(RemoveConfirmControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"NTS Radio 1"}, editor.Removed)

	cmd, closed = d.Click(2)
	assert.False(t, closed)
	assert.Nil(t, cmd)
}
