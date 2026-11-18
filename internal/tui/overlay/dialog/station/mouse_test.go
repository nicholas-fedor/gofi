// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
)

// TestDialogClick covers the clicks on the Add station dialog:
//   - a click on a field focuses it.
//   - a click on Cancel closes the dialog.
//   - a click before or past the controls does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := New(deps(t, radio.NewStations()))

	cmd, closed := d.Click(URLControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, URLControl, d.Focus())

	cmd, closed = d.Click(Fields + 2)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")

	cmd, closed = d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click before the controls does nothing")

	cmd, closed = d.Click(Fields)
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")
}

// TestRemoveDialogClick covers a click on Remove, which removes the station, and one on Cancel.
// Both close the dialog. A place past the buttons does nothing.
func TestRemoveDialogClick(t *testing.T) {
	t.Parallel()

	station := ntsRadio()
	editor := radio.NewStations()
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
