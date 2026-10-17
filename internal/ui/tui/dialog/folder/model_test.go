// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestNew covers the dialog as it opens: an empty path in focus and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(Deps{Check: nil, Keep: nil, Run: nil})

	assert.True(t, d.folder.Empty())
	assert.Equal(t, FieldControl, d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())

	d.Release()
}

// TestDialogLand covers a check the dialog no longer waits for, which is the dialog's and is
// dropped, and a message that is no outcome of its own, which it leaves alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d, kept := folderRig(t)

	d.gen = 2
	_, closed, ok := d.Land(checkedMsg{err: nil, owner: d, root: "/a", gen: 1})
	assert.True(t, ok, "an old check is the dialog's")
	assert.False(t, closed, "and is dropped")
	assert.Empty(t, *kept)

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
