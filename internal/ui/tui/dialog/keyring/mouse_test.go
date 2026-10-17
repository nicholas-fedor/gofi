// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDialogClick covers a click on a choice picking it without closing the dialog, a click on
// Continue carrying out the choice, and a click past the controls doing nothing.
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
