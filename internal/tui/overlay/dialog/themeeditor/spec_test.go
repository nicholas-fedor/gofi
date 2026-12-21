// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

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

// TestSpec covers the theme editor's ask. It opens the editor of a copy, and the editor of a theme
// the user saved in place. While gofi has nothing to keep themes with, it opens none. The spec
// leaves any other message.
func TestSpec(t *testing.T) {
	t.Parallel()

	own := settings.UserTheme(t)
	themes := func() []*theme.Theme { return append(settings.BuiltinThemes(t), own) }
	rt := &dialog.Runtime{Run: designtest.Run(t)}
	spec := Spec(settings.NewThemeFiles(nil), func() {}, themes)

	opened, cmd, ok := spec.Open(rt, ask.EditThemeMsg{Theme: own, InPlace: false})
	require.True(t, ok)
	assert.Nil(t, cmd)
	copied, isEditor := opened.(*editor)
	require.True(t, isEditor)
	assert.Equal(t, newThemeTitle, copied.title)
	assert.Equal(t, "Dusk copy", copied.Draft().Name)

	opened, _, ok = spec.Open(rt, ask.EditThemeMsg{Theme: own, InPlace: true})
	require.True(t, ok)
	edited, isEditor := opened.(*editor)
	require.True(t, isEditor)
	assert.Equal(t, editThemeTitle, edited.title)
	assert.Equal(t, "dusk", edited.Draft().ID)

	opened, cmd, ok = Spec(nil, func() {}, themes).Open(rt, ask.EditThemeMsg{Theme: own, InPlace: false})
	assert.True(t, ok)
	assert.Nil(t, opened, "nothing keeps themes")
	assert.Nil(t, cmd)

	_, _, ok = spec.Open(rt, ask.ImportThemeMsg{})
	assert.False(t, ok)
	assert.Nil(t, spec.Land)
}
