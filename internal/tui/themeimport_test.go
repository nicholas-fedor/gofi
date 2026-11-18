// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
)

// importedTheme returns a theme as an import keeps it, under an ID of its own.
func importedTheme(t *testing.T) *theme.Theme {
	t.Helper()

	th := settings.BuiltinThemes(t)[0]
	th.ID, th.Name = "dusk", "Dusk"

	return th
}

// themeImportBoard returns the Import theme dialog as its board shows it, through the keys a
// user would give it: the file named and read, with the field in focus.
func themeImportBoard(t *testing.T) *themeimportdialog.Dialog {
	t.Helper()

	keeper := settings.NewThemeKeeper(settings.ThemeImport(t))
	d := themeimportdialog.New(themeimportdialog.Deps{
		Keeper: keeper, Read: keeper.ReadTheme, Run: testRun(t),
	}, settings.BuiltinThemes(t))
	d.Paste(settings.BoardThemeFile)

	read, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, read)

	_, _, ok := d.Land(read())
	require.True(t, ok)

	return d
}
