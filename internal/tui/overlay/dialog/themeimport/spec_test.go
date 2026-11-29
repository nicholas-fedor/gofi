// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestSpec covers the Import theme ask: the dialog, no dialog while gofi has nothing to import
// themes with, and any other message, which the spec leaves.
func TestSpec(t *testing.T) {
	t.Parallel()

	themes := func() []*theme.Theme { return settings.BuiltinThemes(t) }
	rt := &dialog.Runtime{Run: designtest.Run(t)}
	keeper := settings.NewThemeKeeper(nil)
	spec := Spec(keeper, keeper.ReadTheme, themes)

	opened, cmd, ok := spec.Open(rt, ask.ImportThemeMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.IsType(t, &importTheme{}, opened)

	opened, cmd, ok = Spec(nil, nil, themes).Open(rt, ask.ImportThemeMsg{})
	assert.True(t, ok)
	assert.Nil(t, opened, "nothing imports themes")
	assert.Nil(t, cmd)

	_, _, ok = spec.Open(rt, ask.EditThemeMsg{Theme: nil, InPlace: false})
	assert.False(t, ok)
	assert.Nil(t, spec.Land)
}
