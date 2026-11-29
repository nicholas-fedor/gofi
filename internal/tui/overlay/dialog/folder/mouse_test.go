// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestDialogClick covers clicks out of the focus order, which do nothing. It also covers Cancel
// closing the dialog and the field taking the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Click(-1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, addCopy) + 1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)

	_, closed = d.Click(designtest.Control(t, d, labelCopy))
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, labelCopy), d.entry.Focus.At)
}
