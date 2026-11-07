// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestSpec covers the Import theme ask: the dialog, no dialog while gofi has nothing to import
// themes with, and any other message, which the spec leaves.
func TestSpec(t *testing.T) {
	t.Parallel()

	themes := func() []*theme.Theme { return designtest.BuiltinThemes(t) }
	rt := &view.Runtime{Run: designtest.Run(t)}
	spec := Spec(designtest.NewThemeKeeper(nil), themes)

	opened, cmd, ok := spec.Open(rt, view.ImportThemeMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.IsType(t, &Dialog{}, opened)

	opened, cmd, ok = Spec(nil, themes).Open(rt, view.ImportThemeMsg{})
	assert.True(t, ok)
	assert.Nil(t, opened, "nothing imports themes")
	assert.Nil(t, cmd)

	_, _, ok = spec.Open(rt, view.EditThemeMsg{Theme: nil, InPlace: false})
	assert.False(t, ok)
	assert.Nil(t, spec.Land)
}
