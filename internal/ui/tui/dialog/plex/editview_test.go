// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestPlexEditDraw covers the Edit dialog's box: titled Edit and the server's name, its Name
// field, Link again at the left, and Cancel and Save at the right.
func TestPlexEditDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 20, pal.Base)
	d := plexEdit(t, nil)

	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 20}, pal)

	plain := cv.Plain()
	for _, want := range []string{"╭─ Edit Plex ─", form.NameCopy, linkAgainCopy, "Cancel    Save"} {
		assert.Contains(t, plain, want)
	}

	assert.Equal(t, form.Gaps(editFields), d.Gaps())
}
