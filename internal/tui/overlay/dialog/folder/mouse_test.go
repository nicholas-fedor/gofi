// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestDialogClick covers clicks out of the focus order, which do nothing. It also covers Cancel
// closing the dialog and the field taking the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Click(-1)
	assert.False(t, closed)

	_, closed = d.Click(form.EntryAction + 1)
	assert.False(t, closed)

	_, closed = d.Click(form.EntryCancel)
	assert.True(t, closed)

	_, closed = d.Click(form.EntryField)
	assert.False(t, closed)
	assert.Equal(t, form.EntryField, d.entry.Focus.At)
}
