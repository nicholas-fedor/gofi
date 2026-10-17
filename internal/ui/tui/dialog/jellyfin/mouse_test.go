// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestJellyfinClick covers a click on the address focusing it without starting Quick Connect, a
// place past the controls clicking nothing, and a click on Cancel closing the dialog.
func TestJellyfinClick(t *testing.T) {
	t.Parallel()

	d := newTestDialog(t, designtest.NewJellyfin(t), nil)

	cmd, closed := d.Click(urlControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, urlControl, d.focus.At, "a click on the address only focuses it")

	cmd, closed = d.Click(passwordControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(quickCancelControl)
	assert.True(t, closed)
}
