// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// formDialog is a form dialog titled Add server with its fields, Cancel and Add, and a status line,
// and lists its blank rows.
type formDialog struct {
	// status is the status line.
	status form.Status
	// labels are the fields' labels, top down, or nil for a Name field alone.
	labels []string
	// name is the first field's text.
	name form.Input
	// focused are the places of the controls drawn in focus, which are the fields, Cancel, and Add.
	focused []int
	// gaps are the rows it names as blank.
	gaps []int
	// recolor draws the status line's mark in the warning color.
	recolor bool
}

// warnDialog is a dialog of a form of three fields that writes a warning under its first field.
type warnDialog struct{}

// failing is a test that records its failures and goes on, so the tests can watch a helper fail.
type failing struct {
	testing.TB

	// errors are the failures reported.
	errors []string
	// stopped reports whether the test was asked to stop.
	stopped bool
}

// The fake is a dialog that lists its blank rows.
var (
	_ dialog.Dialog = (*formDialog)(nil)
	_ box.GapLister = (*formDialog)(nil)
)

// Helper does nothing.
func (*failing) Helper() {}

// Name names the test in the failures it records.
//
// Returns:
//   - string: the name.
func (*failing) Name() string { return "failing" }

// Errorf records a failure.
//
// Parameters:
//   - format: the format.
//   - args: its values.
func (f *failing) Errorf(format string, args ...any) {
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
}

// FailNow records that the test was asked to stop, and goes on.
func (f *failing) FailNow() { f.stopped = true }

// Draw draws the box and the warning.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the box in.
//   - pal: the palette.
func (warnDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, "Warn", box.FormWidth, form.Height(3), pal)

	cv.Text(rect.Col+box.Inset, rect.Row+form.Top+form.Stride-1, "plain http", pal.Style(theme.TextDim, theme.Surface, false), -1)
}

// Draw draws the form in the middle of area.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the form in.
//   - pal: the palette.
func (d *formDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	labels := d.labels
	if labels == nil {
		labels = []string{"Name"}
	}

	inputs := make([]form.Input, len(labels))

	fields := make([]form.Field, 0, len(labels))
	for i, label := range labels {
		input := &inputs[i]
		if i == 0 {
			input = &d.name
		}

		fields = append(fields, form.Field{
			Tag: dialog.ControlZone{Index: i}, Input: input, Label: label, Width: 0, Focused: d.focuses(i),
			Beside: false,
		})
	}

	cancel, add := len(labels), len(labels)+1
	right := []form.Button{
		{Tag: dialog.ControlZone{Index: cancel}, Label: "Cancel", Kind: form.ButtonPlain, Focused: d.focuses(cancel)},
		{Tag: dialog.ControlZone{Index: add}, Label: "Add", Kind: form.ButtonPrimary, Focused: d.focuses(add)},
	}

	rect := box.DrawBox(cv, area, "Add server", box.FormWidth, form.Height(len(labels)), pal)
	form.Draw(cv, &rect, fields, &d.status, nil, right, pal)

	if d.recolor {
		row := rect.Row + form.Top + form.Rows(fields)*form.Stride
		cv.Text(rect.Col+box.Inset, row, style.GlyphFailed, pal.Style(theme.Warning, theme.Surface, false), 1)
	}
}

// Gaps returns the rows the fake names as blank.
//
// Returns:
//   - []int: the rows.
func (d *formDialog) Gaps() []int { return d.gaps }

// Key does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (*formDialog) Key(string, string) (tea.Cmd, bool) { return nil, false }

// Land takes nothing.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
//   - bool: always false.
func (*formDialog) Land(tea.Msg) (tea.Cmd, bool, bool) { return nil, false, false }

// Click does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (*formDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
func (*formDialog) Paste(string) tea.Cmd { return nil }

// Release does nothing.
func (*formDialog) Release() {}

// focuses reports whether the control at a place draws in focus.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - bool: whether it does.
func (d *formDialog) focuses(at int) bool {
	return slices.Contains(d.focused, at)
}

// TestWarningRow covers the row under a form's first field.
func TestWarningRow(t *testing.T) {
	t.Parallel()

	text, paint := WarningRow(t, warnDialog{}, box.FormWidth, 3)
	assert.Equal(t, "plain http", text)
	assert.Equal(t, Palette(t).Style(theme.TextDim, theme.Surface, false), paint)
}

// TestControl covers finding a control by the text it shows as a whole run.
//
// The same text in the title or inside a longer label is passed over. A field shows its text whole
// while it holds the caret. A text that is missing from every control fails the test.
func TestControl(t *testing.T) {
	t.Parallel()

	d := &formDialog{name: form.NewInput("Add"), focused: []int{1}}

	assert.Equal(t, 0, Control(t, d, "Name"))
	assert.Equal(t, 1, Control(t, d, "Cancel"))
	assert.Equal(t, 0, Control(t, d, "Add"), "the field's own text shows on the field first")

	d.focused = []int{0}
	assert.Equal(t, 0, Control(t, d, "Add"), "the field in focus shows its text whole")

	servers := &formDialog{labels: []string{"Server Name", "Name"}}
	assert.Equal(t, 1, Control(t, servers, "Name"), "Server Name holds Name as no whole run")

	failed := &failing{}
	assert.Equal(t, -1, Control(failed, d, "Remove"))
	assert.True(t, failed.stopped)
	require.Len(t, failed.errors, 1)
	assert.Contains(t, failed.errors[0], "no control shows the text")
}

// TestFocused covers the control drawn in focus. A field shows its caret, and a button is
// underlined. The test fails unless exactly one control has the focus.
func TestFocused(t *testing.T) {
	t.Parallel()

	for focus := range 3 {
		assert.Equal(t, focus, Focused(t, &formDialog{focused: []int{focus}}))
	}

	for _, focused := range [][]int{nil, {0, 2}} {
		failed := &failing{}
		assert.Equal(t, -1, Focused(failed, &formDialog{focused: focused}))
		assert.True(t, failed.stopped, "%v", focused)
		require.Len(t, failed.errors, 1)
		assert.Contains(t, failed.errors[0], "one control shows in focus")
	}
}

// TestTitleAndRows covers the title in the top border and the rows inside the border that have
// text.
func TestTitleAndRows(t *testing.T) {
	t.Parallel()

	d := &formDialog{name: form.NewInput("Den"), focused: []int{1}}

	assert.Equal(t, "Add server", Title(t, d))
	assert.Equal(t, []string{"Name", "Den", "Cancel    Add"}, Rows(t, d))
}

// TestOpened covers a spec that returns the secrets gate's ask for its ask and then an ask of its
// own, before it opens the dialog.
func TestOpened(t *testing.T) {
	t.Parallel()

	type opensMsg struct{}

	opened := &formDialog{}
	spec := dialog.Spec{
		Open: func(_ *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg.(type) {
			case ask.AddStationMsg:
				return nil, ask.Ask(ask.SecretsMsg{Then: opensMsg{}, Err: nil}), true
			case opensMsg:
				return opened, ask.Ask(done{}), true
			default:
				return nil, nil, false
			}
		},
		Land: nil, Stray: nil,
	}

	got, cmd := Opened(t, spec, &dialog.Runtime{}, ask.AddStationMsg{})
	assert.Same(t, opened, got)
	require.NotNil(t, cmd)
	assert.Equal(t, done{}, cmd())
}

// TestGapsBlank covers the blank rows of a form, where the ones form.Gaps names pass.
func TestGapsBlank(t *testing.T) {
	t.Parallel()

	GapsBlank(t, "form", &formDialog{gaps: form.Gaps(1)})
}
