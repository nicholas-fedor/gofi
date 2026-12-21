// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
)

// TestRemoveDialogClick covers a click on Remove, which removes the station, and one on Cancel,
// both of which close the dialog. A place past the buttons does nothing.
func TestRemoveDialogClick(t *testing.T) {
	t.Parallel()

	station := ntsRadio()
	editor := radio.NewStations()
	d := newRemove(deps(t, editor), &station)

	cmd, closed := d.Click(removeCancelControl)
	assert.True(t, closed)
	assert.Nil(t, cmd)

	cmd, closed = d.Click(removeConfirmControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"NTS Radio 1"}, editor.Removed)

	cmd, closed = d.Click(2)
	assert.False(t, closed)
	assert.Nil(t, cmd)
}
