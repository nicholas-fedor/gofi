// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// board returns the Import theme dialog as its board shows it. The file is named and read, and
// the field has focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *importTheme: the dialog.
func board(t *testing.T) *importTheme {
	t.Helper()

	d := newImportTheme(keeperDeps(t, settings.NewThemeFiles(settings.ThemeImport(t))), settings.BuiltinThemes(t))
	d.file = form.NewInput(settings.BoardThemeFile)
	d.imported = settings.ThemeImport(t)

	return d
}

// keeperDeps returns the dialog's dependencies over keeper, which reads the files and keeps the
// themes, with its calls run at once.
//
// Parameters:
//   - t: the test.
//   - keeper: the keeper.
//
// Returns:
//   - deps: the dependencies.
func keeperDeps(t *testing.T, keeper *settings.ThemeFiles) deps {
	t.Helper()

	return deps{Keeper: keeper, Read: keeper.ReadTheme, Run: designtest.Run(t)}
}

// TestDialogKey covers the dialog's other input:
//   - esc and Cancel close the dialog.
//   - keys edit nothing while a button has focus, and nor does a paste there.
//   - messages that are not the dialog's are left alone.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := board(t)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.focus.At = cancelControl
	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)

	cmd, closed := d.Key("x", "x")
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Nil(t, d.Paste("x"))
	assert.Equal(t, settings.BoardThemeFile, d.file.Text())

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
}
