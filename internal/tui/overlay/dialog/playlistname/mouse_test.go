// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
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

	_, closed := d.Click(form.EntryCancel)
	assert.True(t, closed)

	_, closed = d.Click(form.EntryAction + 1)
	assert.False(t, closed)

	cmd, closed := d.Click(form.EntryAction)
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(form.EntryField)
	assert.False(t, closed)
	assert.Equal(t, form.EntryField, d.entry.Focus.At)
}
