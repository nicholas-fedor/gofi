// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestClick covers a click on Close closing the dialog, and a place past it clicking nothing.
func TestClick(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	d := newDialog(&asked, time.Now)

	cmd, closed := d.Click(closeControl)
	assert.Nil(t, cmd)
	assert.True(t, closed)

	_, closed = d.Click(closeControl + 1)
	assert.False(t, closed)
}
