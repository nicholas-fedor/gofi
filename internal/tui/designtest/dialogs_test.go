// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// errTest is a failure the tests hand the fakes.
var errTest = errors.New("test failure")

// keyDialog is a dialog that records the keys it takes and lands every message, closing on
// done.
type keyDialog struct {
	// keys records each key and its text.
	keys []string
}

// done is the message that closes a keyDialog.
type done struct{}

// The fake is a dialog.
var _ dialog.Dialog = (*keyDialog)(nil)

// Draw draws nothing.
func (*keyDialog) Draw(*canvas.Canvas, *layout.Rect, *style.Palette) {}

// Key records the key and its text.
func (d *keyDialog) Key(key, text string) (tea.Cmd, bool) {
	d.keys = append(d.keys, key+"="+text)

	return nil, false
}

// Land takes every message, and closes on done.
func (*keyDialog) Land(msg tea.Msg) (tea.Cmd, bool, bool) {
	_, closed := msg.(done)

	return nil, closed, true
}

// Click does nothing.
func (*keyDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste does nothing.
func (*keyDialog) Paste(string) tea.Cmd { return nil }

// Release does nothing.
func (*keyDialog) Release() {}

// TestDialogArea covers the rows above the player of the 120x36 boards.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, DialogArea())
}

// TestRun covers the work a dialog's call runs at once, under the test's context.
func TestRun(t *testing.T) {
	t.Parallel()

	cmd := Run(t)(func(ctx context.Context) tea.Msg { return ctx.Err() })
	assert.Nil(t, cmd())
}

// TestKeys covers each key handed over with the text a key of one character types.
func TestKeys(t *testing.T) {
	t.Parallel()

	d := &keyDialog{}
	Keys(t, d, "x", "enter")

	assert.Equal(t, []string{"x=x", "enter="}, d.keys)
}

// TestLanded covers a call's outcome handed to the dialog, which closes it or not.
func TestLanded(t *testing.T) {
	t.Parallel()

	d := &keyDialog{}

	assert.True(t, Landed(t, d, func() tea.Msg { return done{} }))
	assert.False(t, Landed(t, d, func() tea.Msg { return nil }))
}

// TestNow covers the boards' clock.
func TestNow(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC), Now())
}

// warnDialog is a dialog of a form of three fields that writes a warning under its first field.
type warnDialog struct{}

// Draw draws the box and the warning.
func (warnDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, "Warn", box.FormWidth, form.Height(3), pal)

	cv.Text(rect.Col+box.Inset, rect.Row+form.Top+form.Stride-1, "plain http", pal.Style(theme.TextDim, theme.Surface, false), -1)
}

// TestWarningRow covers the row under a form's first field, as a dialog draws it at 120x36.
func TestWarningRow(t *testing.T) {
	t.Parallel()

	text, paint := WarningRow(t, warnDialog{}, box.FormWidth, 3)
	assert.Equal(t, "plain http", text)
	assert.Equal(t, Palette(t).Style(theme.TextDim, theme.Surface, false), paint)
}
