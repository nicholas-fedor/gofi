// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers four clicks:
//   - a click on a station checks or unchecks it.
//   - a click on the field focuses it.
//   - a click on Import imports.
//   - a click past the controls does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)

	_, closed := d.Click(controls + 2)
	assert.False(t, closed)
	assert.Equal(t, 2, d.pos.Cursor)
	assert.False(t, d.entries[2].checked)

	d.Click(fileControl)
	assert.Equal(t, fileControl, d.focus.At)

	cmd, closed := d.Click(importControl)
	assert.False(t, closed)
	assert.NotNil(t, cmd)

	cmd, closed = d.Click(controls + len(d.entries))
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)
}
