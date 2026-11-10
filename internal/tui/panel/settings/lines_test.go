// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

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

// kinds returns what each line holds, top down.
func kinds(lines []paneLine) []paneKind {
	out := make([]paneKind, 0, len(lines))
	for _, line := range lines {
		out = append(out, line.kind)
	}

	return out
}

// TestPaneRowsGrammar covers the grammar of the section boards. The title comes with a blank
// row, and each row with its hint and a blank row. A row without a hint is followed by a blank
// row alone. A group ends in a rule and a blank row.
func TestPaneRowsGrammar(t *testing.T) {
	t.Parallel()

	pane := newPaneRows("Title", "", nil)
	pane.add("With a hint", "The hint.", noValue(), nil)
	pane.add("Without", "", noValue(), pressAct(nil))
	pane.group()
	pane.item("Item", []paneCell{{text: "cell", at: 10, tone: theme.TextDim}}, noValue(), nil)
	pane.path("Data", "~/data")

	assert.Equal(t, []paneKind{
		paneTitle, paneBlank, paneRow, paneHint, paneBlank, paneRow, paneBlank, paneRule, paneBlank, paneItem, panePath,
	}, kinds(pane.lines))
	assert.Nil(t, pane.lines[0].act, "a title without a button is no stop")
	assert.Equal(t, "The hint.", pane.lines[3].label)
	assert.Equal(t, "~/data", pane.lines[10].value.text)
	assert.Equal(t, []int{5}, paneStops(pane.lines))
}

// TestPaneTitleButton covers a title with a button at the right, which the cursor stops on and
// whose press does what it was given.
func TestPaneTitleButton(t *testing.T) {
	t.Parallel()

	pressed := 0
	pane := newPaneRows("Title", "Go", func(int) tea.Cmd {
		pressed++

		return nil
	})

	require.NotNil(t, pane.lines[0].act)
	assert.Equal(t, []string{"Go"}, pane.lines[0].value.buttons)

	pane.lines[0].act.press(0)
	assert.Equal(t, 1, pressed)
}

// TestPaneToggle covers a boolean setting's row. On is chosen while the setting is on, and Off
// while it is off. The row is a choice between true and false.
func TestPaneToggle(t *testing.T) {
	t.Parallel()

	values := settings.DefaultValues()
	pane := newPaneRows("Title", "", nil)
	pane.toggle("Clip", "", settings.ReplayGainClipKey, values)

	off := values[settings.ReplayGainClipKey]
	off.Text = settings.TextFalse
	values[settings.ReplayGainClipKey] = off

	pane.toggle("Clip", "", settings.ReplayGainClipKey, values)

	assert.Equal(t, []string{onCopy, offCopy}, pane.lines[2].value.pills)
	assert.Equal(t, 0, pane.lines[2].value.chosen)
	assert.Equal(t, 1, pane.lines[4].value.chosen)
	assert.Equal(t, []string{settings.TextTrue, settings.TextFalse}, pane.lines[2].act.choices)
	assert.Equal(t, actChoice, pane.lines[2].act.kind)
}

// TestPaneValues covers the values a line shows: a status with its button, read-only text, a
// stepper's value, and a button on the cursor's row alone.
func TestPaneValues(t *testing.T) {
	t.Parallel()

	status := statusValue(style.GlyphDone, theme.Success, "linked", UnlinkCopy)
	assert.Equal(t, valueStatus, status.kind)
	assert.Equal(t, theme.TextMuted, status.tone)
	assert.Equal(t, []string{UnlinkCopy}, status.buttons)

	text := textValue("", theme.Text, "info", theme.TextMuted)
	assert.Equal(t, valueText, text.kind)

	assert.Equal(t, valueStepper, stepperValue("0.0 dB").kind)
	assert.Equal(t, valueCursorButton, cursorButtonValue(box.RemoveCopy).kind)
	assert.Equal(t, actFlip, flipAct(nil).kind)
	assert.Equal(t, actStepper, stepAct(settings.ReplayGainPreampKey, gainStep, -1, 1).kind)
}
