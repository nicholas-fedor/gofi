// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSoundCloudClick covers clicks on the form: a click on a field focuses it, a place past the
// controls clicks nothing, Add source starts the sign-in, and Cancel closes the dialog.
func TestSoundCloudClick(t *testing.T) {
	t.Parallel()

	d := formDialog(t, newFake(t))

	cmd, closed := d.Click(idControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, idControl, d.focus.At)

	cmd, closed = d.Click(formControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	cmd, closed = d.Click(addControl)
	require.NotNil(t, cmd, "Add source starts the sign-in")
	assert.False(t, closed)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)
}

// TestSoundCloudRenameClick covers clicks on the Edit dialog: a click on the name focuses it, a
// place past the controls clicks nothing, and Cancel closes the dialog.
func TestSoundCloudRenameClick(t *testing.T) {
	t.Parallel()

	d := NewRename(deps(t, newFake(t)), boardSource())

	cmd, closed := d.Click(renameNameControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(renameControls)
	assert.False(t, closed)

	_, closed = d.Click(renameCancelControl)
	assert.True(t, closed)
}
