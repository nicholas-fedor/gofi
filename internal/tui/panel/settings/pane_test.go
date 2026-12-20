// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestPaneChoiceKeys covers a choice under the cursor. Left and right move to the pill beside and
// write it at once. They stop at either end without a write. Enter takes the next pill, from the
// last back to the first.
func TestPaneChoiceKeys(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	require.Equal(t, 1, rig.state.stop(), "the board's cursor is on ReplayGain")

	rig.press(t, "right")
	assert.Equal(t, "auto", rig.state.values.Text(settings.ReplayGainKey))

	rig.press(t, "right")
	rig.press(t, "l")
	assert.Equal(t, []string{settings.ReplayGainKey + "=auto"}, rig.store.Writes(), "the last pill writes nothing more")

	rig.press(t, "enter")
	assert.Equal(t, "off", rig.state.values.Text(settings.ReplayGainKey), "enter goes round to the first pill")

	rig.press(t, "left")
	assert.Equal(t, "off", rig.state.values.Text(settings.ReplayGainKey))

	rig.press(t, "h", "enter", "enter")
	assert.Equal(t, "album", rig.state.values.Text(settings.ReplayGainKey))
	assert.Equal(t, []string{
		settings.ReplayGainKey + "=auto", settings.ReplayGainKey + "=off", settings.ReplayGainKey + "=track", settings.ReplayGainKey + "=album",
	}, rig.store.Writes())
}

// TestPaneStepperKeys covers a stepper under the cursor. Left and right step it by its step and
// write it, within the setting's range. Enter does nothing.
func TestPaneStepperKeys(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.press(t, "down")
	require.Equal(t, 2, rig.state.stop(), "the cursor is on the preamp")

	rig.press(t, "right", "right", "left")
	assert.InDelta(t, 0.5, rig.state.values.Number(settings.ReplayGainPreampKey), 1e-9)

	rig.press(t, "enter")
	assert.Equal(t, []string{settings.ReplayGainPreampKey + "=0.5", settings.ReplayGainPreampKey + "=1", settings.ReplayGainPreampKey + "=0.5"}, rig.store.Writes())

	rig.press(t, "down", "down")
	require.Equal(t, 4, rig.state.stop(), "the cursor is on the fallback gain")

	for range 20 {
		rig.press(t, "left")
	}

	assert.InDelta(t, -15.0, rig.state.values.Number(settings.ReplayGainFallbackKey), 1e-9, "the gain stops at its range")
	assert.Len(t, rig.store.Writes(), 3+18, "the steps past the end write nothing")
}

// TestPaneRateMenu covers the Sample rate picker. Enter opens its menu with the cursor on the
// setting's rate. The list keys move the cursor. Enter chooses and writes the rate, which the
// picker then names at its width. Esc closes the menu without choosing.
func TestPaneRateMenu(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")
	rig.press(t, "up", "up")
	require.Equal(t, 0, rig.state.stop(), "the cursor is on the sample rate")

	rig.press(t, "enter")
	require.NotNil(t, rig.state.MenuOf(settings.SampleRateKey))
	assert.Equal(t, 0, rig.state.menu.Cursor, "the cursor starts on Auto")
	assert.Equal(t, []string{"Auto", "44.1 kHz", "48 kHz", "88.2 kHz", "96 kHz", "176.4 kHz", "192 kHz"},
		menuNames(rig.state.menu))
	assert.Equal(t, pane.MenuInset+len("176.4 kHz"), rig.state.menu.Width, "the menu fits its longest rate")

	rig.typeKeys(t, "down", "down", "down", "down", "enter")
	assert.Nil(t, rig.state.menu)
	assert.Equal(t, "96000", rig.state.values.Text(settings.SampleRateKey))

	picker := rig.state.lines()[2].Value
	assert.Equal(t, "96 kHz", picker.Text)
	assert.Equal(t, len("96 kHz")+pane.PickerPad, picker.Width)

	rig.press(t, "enter")
	rig.typeKeys(t, "down", "esc")
	assert.Nil(t, rig.state.menu)
	assert.Equal(t, []string{settings.SampleRateKey + "=96000"}, rig.store.Writes(), "esc chooses nothing")
}

// menuNames returns the names of a picker menu's entries.
//
// Parameters:
//   - open: the menu.
//
// Returns:
//   - []string: the names, in order.
func menuNames(open *pane.PickerMenu) []string {
	names := make([]string, 0, len(open.Rows))
	for _, row := range open.Rows {
		names = append(names, row.Name)
	}

	return names
}

// TestPaneMoves covers the list keys moving the cursor between the lines it stops on, from the
// first to the last. Esc goes back to the section list. Keys the pane has no use for are left to
// the parent.
func TestPaneMoves(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-playback-120x36")

	rig.press(t, "up", "up")
	assert.Equal(t, 0, rig.state.stop())

	rig.press(t, "G")
	assert.Equal(t, 5, rig.state.stop(), "the Equalizer row is last")

	rig.press(t, "k")
	assert.Equal(t, 4, rig.state.stop())

	cmd, used := rig.state.Key("space", "")
	assert.Nil(t, cmd)
	assert.False(t, used, "space plays and pauses")

	_, used = rig.state.Key(keymap.Esc, "")
	assert.True(t, used)
	assert.True(t, rig.state.listFocus)
}

// TestPaneButtons covers a row of buttons under the cursor. Left and right move the focus between
// them, and a move of the cursor puts the focus back on the first. Enter presses the one in focus.
func TestPaneButtons(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-library-120x36")
	rig.press(t, "g")
	require.Equal(t, 0, rig.state.stop(), "the cursor is on Music folders")

	pressed := rig.press(t, "enter")
	require.Len(t, pressed, 1)
	assert.IsType(t, ask.AddFolderMsg{}, pressed[0])

	rig.press(t, "right", "right")
	assert.Equal(t, 1, rig.state.button)
	assert.Equal(t, []tea.Msg{pane.ActionMsg{Act: pane.ActionRescan}}, rig.press(t, "enter"))

	rig.press(t, "left")
	assert.Equal(t, 0, rig.state.button)

	rig.press(t, "right", "down")
	assert.Equal(t, 0, rig.state.button, "a move of the cursor puts the focus back on the first button")
}

// TestPaneFlip covers a list row that the arrows and enter flip alike, as a source's in search
// does through the Sources view's admin.
func TestPaneFlip(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-sources-120x36")
	view := rig.view
	require.Equal(t, 4, rig.state.stop(), "the cursor is on Plex")

	for i, key := range []string{"left", "right", "enter"} {
		msgs := rig.press(t, key)
		require.Len(t, msgs, 1, key)

		searched, ok := msgs[0].(panelview.SourceSearchMsg)
		require.True(t, ok, key)
		assert.Equal(t, accounts.PlexKey, searched.Key)
		assert.Equal(t, i%2 == 0, searched.On, "each key flips Plex, which starts out of search")

		view.Update(searched)
	}
}

// TestPaneEmpty covers a section whose lines the cursor stops on none of: the keys do nothing.
func TestPaneEmpty(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-advanced-120x36")
	rows := pane.NewRows("", "", nil)
	rows.Blank()

	lines := rows.Lines()
	require.Empty(t, pane.Stops(lines), "the cursor stops on no line")

	for _, key := range []string{"left", "right", "enter", "down"} {
		cmd, used := rig.state.paneKey(key, lines)
		assert.Nil(t, cmd, key)
		assert.True(t, used, key)
	}
}
