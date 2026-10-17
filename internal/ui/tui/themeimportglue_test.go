// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// importedTheme returns a theme as an import keeps it, under an ID of its own.
func importedTheme(t *testing.T) *theme.Theme {
	t.Helper()

	th := designtest.BuiltinThemes(t)[0]
	th.ID, th.Name = "dusk", "Dusk"

	return th
}

// TestImportThemeOpens covers i in the Settings view and a click on Import… opening the Import
// theme dialog, and a model with nothing to import themes with opening none.
func TestImportThemeOpens(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.opts.ThemeFiles = &fakeThemeKeeper{imported: designtest.ThemeImport(t)}

	rig.send(t, keyRune(','))
	require.NotNil(t, rig.model.view.settings)

	rig.send(t, keyRune('i'))
	require.IsType(t, &themeimportdialog.Dialog{}, rig.model.view.dialog)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Nil(t, rig.model.view.dialog)

	assert.Nil(t, themeImportZone{}.click(rig.model))
	require.IsType(t, &themeimportdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.ThemeFiles = nil
	rig.model.openThemeImport()
	assert.Nil(t, rig.model.view.dialog)
}

// TestSettingsAdd covers a theme just imported joining the Settings view's list with the cursor
// on it, painting the screen, and kept in the settings: ui.theme names it, and ui.appearance
// keeps the appearance chosen.
func TestSettingsAdd(t *testing.T) {
	t.Parallel()

	rig := newBoardRig(t)
	kept := importedTheme(t)

	cmd := rig.state.add(kept)
	require.NotNil(t, cmd)
	assert.IsType(t, settingsSavedMsg{}, cmd())

	assert.Equal(t, []string{themeSetting + "=dusk", appearanceSetting + "=" + appearanceAuto}, rig.store.writes)
	assert.Equal(t, "dusk/"+appearanceAuto, rig.applied[len(rig.applied)-1])
	assert.Equal(t, kept, rig.state.choices[rig.state.list.Cursor].theme)
	assert.Equal(t, rig.state.pick, rig.state.kept)
}

// TestThemeKept covers a kept theme joining the model's themes and the Settings view's list,
// painting the screen and kept as the theme in use, a theme kept while Settings is closed
// painting the screen, and a failed keep logged.
func TestThemeKept(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.send(t, keyRune(','))

	kept := importedTheme(t)
	rig.send(t, themeimportdialog.KeptMsg{Err: nil, Owner: nil, Kept: kept, Gen: 0})

	assert.Contains(t, rig.model.opts.Themes, kept)
	assert.Equal(t, kept.ID, rig.model.opts.Theme)

	settings := rig.model.view.settings
	require.NotNil(t, settings)
	assert.Equal(t, kept.ID, settings.kept.name, "the import is kept, so esc keeps it")
	assert.Equal(t, kept, settings.choices[len(settings.choices)-1].theme)

	closed := newFlowRig(t, false)
	closed.send(t, themeimportdialog.KeptMsg{Err: nil, Owner: nil, Kept: importedTheme(t), Gen: 0})
	assert.Equal(t, "dusk", closed.model.opts.Theme)

	failed := newFlowRig(t, false)
	failed.send(t, themeimportdialog.KeptMsg{Err: theme.ErrThemeTaken, Owner: nil, Kept: importedTheme(t), Gen: 0})
	assert.NotEqual(t, "dusk", failed.model.opts.Theme)
	assert.Contains(t, failed.log.String(), "could not keep the imported theme")
}

// themeImportBoard returns the Import theme dialog as its board shows it, through the keys a
// user would give it: the file named and read, with the field in focus.
func themeImportBoard(t *testing.T) *themeimportdialog.Dialog {
	t.Helper()

	d := themeimportdialog.New(themeimportdialog.Deps{
		Keeper: designtest.NewThemeKeeper(designtest.ThemeImport(t)), Run: testRun(t),
	}, designtest.BuiltinThemes(t))
	d.Paste(designtest.BoardThemeFile)

	read, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, read)

	_, _, ok := d.Land(read())
	require.True(t, ok)

	return d
}
