// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestDialogDraw covers the dialog drawn in the flow dialogs' style, in the middle of the area
// above the player. It shows the title, the Folder field, and Cancel and Add.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)
	d.Paste("~/Music")

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Add folder ─")
	assert.Contains(t, plain, labelCopy)
	assert.Contains(t, plain, "~/Music▏")
	assert.Contains(t, plain, "Cancel    Add")
	assert.Equal(t, form.Gaps(1), d.Gaps())
	assert.Equal(t, 1, strings.Count(plain, "╭─"))
}
