// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers a click on a station checking or unchecking it, one on the field
// focusing it, one on Import importing, and one past the controls doing nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := readBoardPlaylist(t)

	_, closed := d.Click(Controls + 2)
	assert.False(t, closed)
	assert.Equal(t, 2, d.pos.Cursor)
	assert.False(t, d.entries[2].checked)

	d.Click(FileControl)
	assert.Equal(t, FileControl, d.focus.At)

	cmd, closed := d.Click(ImportControl)
	assert.False(t, closed)
	assert.NotNil(t, cmd)

	cmd, closed = d.Click(Controls + len(d.entries))
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(CancelControl)
	assert.True(t, closed)
}
