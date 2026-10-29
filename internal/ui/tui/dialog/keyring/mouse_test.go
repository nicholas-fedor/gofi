// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDialogClick covers three clicks:
//   - a click on a choice picks it without closing the dialog.
//   - a click on Continue carries out the choice.
//   - a click past the controls does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := board()

	cmd, closed := d.Click(SkipControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, SkipControl, d.Choice())

	cmd, closed = d.Click(continueControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)

	picked, ok := cmd().(PickedMsg[string])
	require.True(t, ok)
	assert.Equal(t, SkipControl, picked.Choice)

	cmd, closed = d.Click(controls)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}
