// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestDialogClick covers clicks on the controls:
//   - Cancel closes the dialog.
//   - a place past the controls clicks nothing.
//   - the save saves.
//   - the field takes the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := testDialog(t, nil)
	d.Paste("Trip Hop")

	_, closed := d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)

	_, closed = d.Click(designtest.Control(t, d, createCopy) + 1)
	assert.False(t, closed)

	cmd, closed := d.Click(designtest.Control(t, d, createCopy))
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, form.NameCopy))
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, form.NameCopy), d.entry.Focus.At)
}
