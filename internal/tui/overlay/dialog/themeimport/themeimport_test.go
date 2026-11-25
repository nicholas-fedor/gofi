// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport_test

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gofisettings "github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// Text the frame shows of the Settings view and the Import theme dialog.
const (
	// settingsTitle is the Settings view's panel title.
	settingsTitle = "╭─ Settings"
	// dialogTitle is the Import theme dialog's title.
	dialogTitle = "Import theme"
	// importButton is the Settings view's Import… button.
	importButton = "Import…"
	// duskInUse is the Appearance section's name of the theme in use, when it is the import.
	duskInUse = "Dusk ▾"
	// gofiInUse is the Appearance section's name of the theme in use, when it is gofi Dark.
	gofiInUse = "gofi Dark ▾"
	// duskRow is the import's row of the theme list.
	duskRow = "Dusk                 dark"
)

// importedTheme returns a theme as an import keeps it, under an ID of its own.
func importedTheme(t *testing.T) *theme.Theme {
	t.Helper()

	th := settings.BuiltinThemes(t)[0]
	th.ID, th.Name = "dusk", "Dusk"

	return th
}

// shownText returns the frame a rig shows as one string, its rows joined by newlines.
func shownText(r *rig.Rig) string {
	return r.Frame()
}

// storedTheme returns the ui.theme value a rig's session keeps.
func storedTheme(t *testing.T, r *rig.Rig) string {
	t.Helper()

	stored, err := r.Session.Settings.Get(t.Context(), gofisettings.ThemeKey)
	require.NoError(t, err)

	return stored.Text
}

// TestImportThemeOpens covers i in the Settings view and a click on Import… opening the Import
// theme dialog.
func TestImportThemeOpens(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &rig.ThemeKeeper{
			ReadErr: nil, SaveErr: nil, KeepErr: nil, ExportErr: nil, LoadErr: nil,
			Imported: settings.ThemeImport(t), ExportPath: "", SavePath: "", Created: nil, Replaced: nil,
			Reads: nil, Kept: nil, Exported: nil, Loaded: nil, Loads: 0,
		}
		r := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil,
			Options: func(opts *assembly.Options) { opts.ThemeFiles, opts.ReadTheme = keeper, keeper.ReadTheme },
		})
		r.Size(120, 36)

		r.Press(keymap.Settings)
		require.Contains(t, shownText(r), settingsTitle)
		require.NotContains(t, shownText(r), dialogTitle)

		r.Press(keymap.Import)
		require.Contains(t, shownText(r), dialogTitle)

		r.Press(keymap.Esc)
		require.NotContains(t, shownText(r), dialogTitle)
		require.Contains(t, shownText(r), settingsTitle)

		r.Click(r.Cell(importButton))
		require.Contains(t, shownText(r), dialogTitle)
	})
}

// TestThemeKept covers a kept theme joining the model's themes and the Settings view's list. The
// theme paints the screen and is kept as the theme in use. A theme kept while Settings is closed
// paints the screen. A failed keep is logged.
func TestThemeKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		pal := designtest.Palette(t)
		selected := designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true))

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		r.Size(120, 36)
		r.Press(keymap.Settings)
		require.Contains(t, shownText(r), gofiInUse)
		require.NotContains(t, shownText(r), duskRow)

		kept := importedTheme(t)
		r.Send(ask.ThemeKeptMsg{Err: nil, Owner: nil, Kept: kept, Gen: 0})

		assert.Contains(t, shownText(r), duskRow)
		assert.Contains(t, shownText(r), duskInUse)
		assert.Equal(t, kept.ID, storedTheme(t, r))

		_, row := r.Cell(duskRow)
		assert.Equal(t, selected, designtest.StyleAt(t, r.Rows()[row], kept.Name),
			"the cursor is on the import")
		assert.Contains(t, r.Lines()[row+1], "───", "the import is at the end of the list")

		r.Press(keymap.Settings)
		require.NotContains(t, shownText(r), settingsTitle)

		r.Press(keymap.Settings)
		assert.Contains(t, shownText(r), duskInUse, "the import is kept, so closing keeps it")
		assert.Equal(t, kept.ID, storedTheme(t, r), "the import is kept, so closing keeps it")

		closed := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: nil})
		closed.Size(120, 36)
		closed.Send(ask.ThemeKeptMsg{Err: nil, Owner: nil, Kept: importedTheme(t), Gen: 0})
		closed.Press(keymap.Settings)
		assert.Contains(t, shownText(closed), duskInUse)

		log := &strings.Builder{}
		failed := rig.New(t, &rig.Config{
			Settings: nil, Sources: nil, Options: func(opts *assembly.Options) { opts.Log = zerolog.New(log) },
		})
		failed.Size(120, 36)
		failed.Send(ask.ThemeKeptMsg{Err: keeper.ErrThemeTaken, Owner: nil, Kept: importedTheme(t), Gen: 0})
		failed.Press(keymap.Settings)
		assert.Contains(t, shownText(failed), gofiInUse)
		assert.NotContains(t, shownText(failed), duskRow)
		assert.Contains(t, log.String(), "could not keep the imported theme")
	})
}
