// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestWelcomeClick covers three clicks:
//   - a click on a folder focuses it without pressing it.
//   - a click on a button focuses and presses it.
//   - a click outside the focus order does nothing.
func TestWelcomeClick(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	cmd, closed := d.Click(len(d.controls()))
	assert.Nil(t, cmd)
	assert.False(t, closed)

	cmd, closed = d.Click(3)
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, ask.AddSourceMsg{Kind: accounts.KindSubsonic}, cmd())
	assert.Equal(t, navidromeControl, d.focused())

	cmd, closed = d.Click(0)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on a folder focuses it")
	assert.Equal(t, folderControl, d.focused())
}
