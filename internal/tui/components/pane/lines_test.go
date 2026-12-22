// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// kinds returns the kind of each line from the top down.
//
// Parameters:
//   - lines: the lines.
//
// Returns:
//   - []lineKind: the kinds.
func kinds(lines []Line) []lineKind {
	out := make([]lineKind, 0, len(lines))
	for _, line := range lines {
		out = append(out, line.kind)
	}

	return out
}

// TestPaneRowsGrammar covers the grammar of the section boards.
//
// The title comes with a blank row, and each row with its hint and a blank row. A row without a
// hint is followed by a blank row alone. A group ends in a rule and a blank row.
func TestPaneRowsGrammar(t *testing.T) {
	t.Parallel()

	rows := NewRows("Title", "", nil)
	rows.Add("With a hint", "The hint.", NoValue(), nil)
	rows.Add("Without", "", NoValue(), PressAct(nil))
	rows.Group()
	rows.Item("Item", []Cell{{Text: "cell", At: 10, Tone: theme.TextDim}}, NoValue(), nil)
	rows.Path("Data", "~/data")

	lines := rows.Lines()

	assert.Equal(t, []lineKind{
		lineTitle, lineBlank, lineRow, lineHint, lineBlank, lineRow, lineBlank, lineRule, lineBlank, lineItem, linePath,
	}, kinds(lines))
	assert.Nil(t, lines[0].Act, "a title without a button is no stop")
	assert.Equal(t, "The hint.", lines[3].Label)
	assert.Equal(t, "~/data", lines[10].Value.Text)
	assert.Equal(t, []int{5}, Stops(lines))
}

// TestPaneTitleButton covers a title with a button at the right, which the cursor stops on and
// whose press does what it was given.
func TestPaneTitleButton(t *testing.T) {
	t.Parallel()

	pressed := 0
	lines := NewRows("Title", "Go", func(int) tea.Cmd {
		pressed++

		return nil
	}).Lines()

	require.NotNil(t, lines[0].Act)
	assert.Equal(t, []string{"Go"}, lines[0].Value.Buttons)

	lines[0].Act.Press(0)
	assert.Equal(t, 1, pressed)
}

// TestPaneToggle covers a boolean setting's row. On is chosen while the setting is on, and Off
// while it is off. The row is a choice between true and false.
func TestPaneToggle(t *testing.T) {
	t.Parallel()

	values := settings.DefaultValues()
	rows := NewRows("Title", "", nil)
	rows.Toggle("Clip", "", settings.ReplayGainClipKey, values)

	off := values[settings.ReplayGainClipKey]
	off.Text = settings.TextFalse
	values[settings.ReplayGainClipKey] = off

	rows.Toggle("Clip", "", settings.ReplayGainClipKey, values)

	lines := rows.Lines()

	assert.Equal(t, []string{onCopy, offCopy}, lines[2].Value.Pills)
	assert.Equal(t, 0, lines[2].Value.Chosen)
	assert.Equal(t, 1, lines[4].Value.Chosen)
	assert.Equal(t, []string{settings.TextTrue, settings.TextFalse}, lines[2].Act.Choices)
	assert.Equal(t, ActChoice, lines[2].Act.Kind)
}

// TestPaneValues covers the values a line shows, which are a status with its button, read-only
// text, a stepper's value, and a button on the cursor's row alone.
func TestPaneValues(t *testing.T) {
	t.Parallel()

	status := StatusValue(style.GlyphDone, theme.Success, "linked", "Unlink")
	assert.Equal(t, ValueStatus, status.Kind)
	assert.Equal(t, theme.TextMuted, status.Tone)
	assert.Equal(t, []string{"Unlink"}, status.Buttons)

	text := TextValue("", theme.Text, "info", theme.TextMuted)
	assert.Equal(t, ValueText, text.Kind)

	assert.Equal(t, ValueStepper, StepperValue("0.0 dB").Kind)
	assert.Equal(t, ValueCursorButton, CursorButtonValue(box.RemoveCopy).Kind)
	assert.Equal(t, ActFlip, FlipAct(nil).Kind)
	assert.Equal(t, ActStepper, StepAct(settings.ReplayGainPreampKey, 0.5, -1, 1).Kind)
}
