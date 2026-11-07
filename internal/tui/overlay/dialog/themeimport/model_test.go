// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// TestNew covers the dialog as it opens: its field empty and in focus, no file read and no
// status line. A message that is no outcome of its own is left alone, and its release drops
// nothing.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(deps(t, settings.NewThemeKeeper(nil)), nil)

	assert.True(t, d.file.Empty())
	assert.Nil(t, d.imported)
	assert.Equal(t, FileControl, d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
}
