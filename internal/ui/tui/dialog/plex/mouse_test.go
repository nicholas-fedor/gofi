// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// TestPlexClick covers clicks on Link Plex: Copy link copies the link page, a place outside the
// controls clicks nothing, and Cancel closes the dialog.
func TestPlexClick(t *testing.T) {
	t.Parallel()

	d, _, _ := startedPlex(t, designtest.NewPlex(t), "")

	cmd, closed := d.Click(copyControl)
	require.NotNil(t, cmd)
	assert.False(t, closed)

	cmd, closed = d.Click(codeControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)
}

// TestPlexEditClick covers clicks on the Edit dialog: a click on the name only focuses it, a place
// outside the controls clicks nothing, and Link again closes the dialog and asks for Link Plex.
func TestPlexEditClick(t *testing.T) {
	t.Parallel()

	d := plexEdit(t, nil)

	cmd, closed := d.Click(editNameControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on the name only focuses it")

	cmd, closed = d.Click(editControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	cmd, closed = d.Click(editLinkControl)
	require.NotNil(t, cmd)
	assert.True(t, closed)
	assert.Equal(t, signindialog.AgainMsg{Key: boardPlexKey}, cmd())
}
