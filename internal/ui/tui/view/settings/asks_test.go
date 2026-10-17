// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAction covers the command that asks the caller for an action, with what it is for.
func TestAction(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ActionMsg{Arg: "/music", Act: ActionRemoveFolder}, action(ActionRemoveFolder, "/music")())
}

// TestThemeAsk covers i, n and e asking for the Import theme dialog and the theme editor, and
// any other key asking for nothing.
func TestThemeAsk(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]any{
		importKey: ImportAskMsg{}, newThemeKey: NewThemeAskMsg{}, editThemeKey: EditThemeAskMsg{},
	} {
		cmd, ok := themeAsk(key)
		require.True(t, ok, key)
		assert.Equal(t, want, cmd(), key)
	}

	cmd, ok := themeAsk("x")
	assert.False(t, ok)
	assert.Nil(t, cmd)
}
