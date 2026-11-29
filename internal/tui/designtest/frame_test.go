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

// formDialog is a form dialog titled Add server with its fields, then Cancel and Add, and a status
// line. It names its blank rows.
type formDialog struct {
	// status is the status line.
	status form.Status
	// labels are the fields' labels, top down, or nil for a Name field alone.
	labels []string
	// name is the first field's text.
	name form.Input
	// focused are the places of the controls drawn in focus: the fields, Cancel and Add.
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

// The fake is a dialog that names its blank rows.
var (
	_ dialog.Dialog = (*formDialog)(nil)
	_ box.GapLister = (*formDialog)(nil)
)

// Helper does nothing.
func (*failing) Helper() {}

// Name names the test in the failures it records.
func (*failing) Name() string { return "failing" }

// Errorf records a failure.
func (f *failing) Errorf(format string, args ...any) {
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
}

// FailNow records that the test was asked to stop, and goes on.
func (f *failing) FailNow() { f.stopped = true }

// Draw draws the box and the warning.
func (warnDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, "Warn", box.FormWidth, form.Height(3), pal)

	cv.Text(rect.Col+box.Inset, rect.Row+form.Top+form.Stride-1, "plain http", pal.Style(theme.TextDim, theme.Surface, false), -1)
}

// Draw draws the form in the middle of area.
func (d *formDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	labels := d.labels
	if labels == nil {
		labels = []string{"Name"}
	}

	inputs := make([]form.Input, len(labels))
	inputs[0] = d.name

	fields := make([]form.Field, 0, len(labels))
	for i, label := range labels {
		fields = append(fields, form.Field{
			Tag: dialog.ControlZone{Index: i}, Input: &inputs[i], Label: label, Width: 0, Focused: d.focuses(i),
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
func (d *formDialog) Gaps() []int { return d.gaps }

// Key does nothing.
func (*formDialog) Key(string, string) (tea.Cmd, bool) { return nil, false }

// Land takes nothing.
func (*formDialog) Land(tea.Msg) (tea.Cmd, bool, bool) { return nil, false, false }

// Click does nothing.
func (*formDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste does nothing.
func (*formDialog) Paste(string) tea.Cmd { return nil }

// Release does nothing.
func (*formDialog) Release() {}

// focuses reports whether the control at a place draws in focus.
func (d *formDialog) focuses(at int) bool {
	return slices.Contains(d.focused, at)
}

// TestWarningRow covers the row under a form's first field, as a dialog draws it at 120x36.
func TestWarningRow(t *testing.T) {
	t.Parallel()

	text, paint := WarningRow(t, warnDialog{}, box.FormWidth, 3)
	assert.Equal(t, "plain http", text)
	assert.Equal(t, Palette(t).Style(theme.TextDim, theme.Surface, false), paint)
}

// TestControl covers finding a control by the text it shows as a whole run. The same text in the
// title, inside a longer label or right before the caret is passed over. A text no control shows
// fails the test.
func TestControl(t *testing.T) {
	t.Parallel()

	d := &formDialog{name: form.NewInput("Add"), focused: []int{1}}

	assert.Equal(t, 0, Control(t, d, "Name"))
	assert.Equal(t, 1, Control(t, d, "Cancel"))
	assert.Equal(t, 0, Control(t, d, "Add"), "the field's own text shows on the field first")

	d.focused = []int{0}
	assert.Equal(t, 2, Control(t, d, "Add"), "the text before the caret runs on, and the title's Add is on no control")

	servers := &formDialog{labels: []string{"Server Name", "Name"}}
	assert.Equal(t, 1, Control(t, servers, "Name"), "Server Name holds Name as no whole run")

	failed := &failing{}
	assert.Equal(t, -1, Control(failed, d, "Remove"))
	assert.True(t, failed.stopped)
	require.Len(t, failed.errors, 1)
	assert.Contains(t, failed.errors[0], "no control shows the text")
}

// TestFocused covers the control drawn in focus: a field by its caret and a button by its
// underline. No control in focus, or two, fails the test.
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

// TestStatusLine covers reading the status line in each tone, and a blank one. A failure mark in
// the warning color fails the test.
func TestStatusLine(t *testing.T) {
	t.Parallel()

	for _, want := range []form.Status{
		{Text: "Connecting…", Tone: form.ToneBusy},
		{Text: "Connected", Tone: form.ToneDone},
		{Text: "Refused", Tone: form.ToneFailed},
		{Text: "No JavaScript runtime", Tone: form.ToneWarn},
		{Text: "", Tone: form.ToneNone},
	} {
		assert.Equal(t, want, StatusLine(t, &formDialog{status: want}))
	}

	failed := &failing{}
	recolored := &formDialog{status: form.Status{Text: "Refused", Tone: form.ToneFailed}, recolor: true}
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, StatusLine(failed, recolored))
	assert.True(t, failed.stopped)
	require.Len(t, failed.errors, 1)
	assert.Contains(t, failed.errors[0], "the status line's mark shows in no tone")
}

// TestTitleAndRows covers the title in the top border and the rows inside the border that hold
// text.
func TestTitleAndRows(t *testing.T) {
	t.Parallel()

	d := &formDialog{name: form.NewInput("Den"), focused: []int{1}}

	assert.Equal(t, "Add server", Title(t, d))
	assert.Equal(t, []string{"Name", "Den", "Cancel    Add"}, Rows(t, d))
}

// TestOpened covers a spec that answers its ask with the secrets gate's, then with an ask of its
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

// TestGapsBlank covers the blank rows of a form: the ones form.Gaps names pass.
func TestGapsBlank(t *testing.T) {
	t.Parallel()

	GapsBlank(t, "form", &formDialog{gaps: form.Gaps(1)})
}
