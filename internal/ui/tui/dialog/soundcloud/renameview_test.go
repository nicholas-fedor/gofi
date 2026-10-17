// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSoundCloudRenameDraw covers the Edit dialog's box: titled Edit and the source's name, its
// Name field, and Cancel and Save at the right.
func TestSoundCloudRenameDraw(t *testing.T) {
	t.Parallel()

	d := NewRename(deps(t, newFake(t)), boardSource())

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Edit SoundCloud ─")
	assert.Contains(t, plain, form.NameCopy)
	assert.Contains(t, plain, "Cancel    Save")
	assert.Equal(t, form.Gaps(renameFields), d.Gaps())
}
