// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWelcomeClick covers a click focusing a folder without pressing it, a click on a button
// focusing and pressing it, and a click outside the focus order doing nothing.
func TestWelcomeClick(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	cmd, action := d.Click(len(d.controls()))
	assert.Nil(t, cmd)
	assert.Equal(t, Stays, action)

	cmd, action = d.Click(3)
	assert.Nil(t, cmd)
	assert.Equal(t, OpensNavidrome, action)
	assert.Equal(t, Navidrome, d.Focused())

	cmd, action = d.Click(0)
	assert.Nil(t, cmd)
	assert.Equal(t, Stays, action, "a click on a folder focuses it")
	assert.Equal(t, Folder, d.Focused())
}
