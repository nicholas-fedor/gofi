// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestThemeKeeper covers the fake reading every file as the board's import and keeping every
// theme, recording each, or failing as it is told to.
func TestThemeKeeper(t *testing.T) {
	t.Parallel()

	imported := ThemeImport(t)
	keeper := NewThemeKeeper(imported)

	read, err := keeper.ReadTheme(t.Context(), BoardThemeFile, nil)
	require.NoError(t, err)
	assert.Same(t, imported, read)
	assert.Equal(t, "rose-pine-moon", read.Adjusted.ID)
	assert.Len(t, read.Adjustments, 2)

	require.NoError(t, keeper.KeepTheme(t.Context(), imported.Adjusted))

	keeper.ReadErr, keeper.KeepErr = errTest, errTest

	_, err = keeper.ReadTheme(t.Context(), "other", nil)
	require.ErrorIs(t, err, errTest)
	require.ErrorIs(t, keeper.KeepTheme(t.Context(), imported.Adjusted), errTest)

	assert.Equal(t, []string{BoardThemeFile, "other"}, keeper.Reads)
	assert.Equal(t, []*theme.Theme{imported.Adjusted, imported.Adjusted}, keeper.Kept)
	assert.NotEmpty(t, BuiltinThemes(t))
}
