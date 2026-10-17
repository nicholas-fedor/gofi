// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSubsonicEditClick covers clicks: a click on a field focuses it, a click on Cancel closes
// the dialog, and a click outside the controls changes nothing.
func TestSubsonicEditClick(t *testing.T) {
	t.Parallel()

	d := subsonicEdit(t, nil)

	cmd, closed := d.Click(subsonicEditUserControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Same(t, &d.user, d.field())

	_, closed = d.Click(subsonicEditControls)
	assert.False(t, closed)
	assert.Same(t, &d.user, d.field())

	_, closed = d.Click(subsonicEditCancelControl)
	assert.True(t, closed)
}

// TestSubsonicEditDraw covers what the dialog draws besides its board: a password typed in shows
// masked in place of unchanged, and a plain http address outside a private network gets its
// warning under the Server URL once the field loses focus.
func TestSubsonicEditDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := subsonicEdit(t, nil)
	d.url = form.NewInput("http://music.example.com")
	d.password.Insert("abc")

	cv := canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "Edit Navidrome")
	assert.Contains(t, plain, "•••")
	assert.NotContains(t, plain, form.UnchangedCopy)
	assert.Contains(t, plain, strings.TrimSpace(form.PlainWarningCopy))
}
