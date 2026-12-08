// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that
// run the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNew covers the dialog as it opens, with its field empty and in focus, before a file is read
// or a status line shows. A message that is no outcome of its own is left alone, and its release
// drops nothing.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newImportTheme(keeperDeps(t, settings.NewThemeFiles(nil)), nil)

	assert.True(t, d.file.Empty())
	assert.Nil(t, d.imported)
	assert.Equal(t, fileControl, d.focus.At)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
}
