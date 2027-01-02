// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"image/color"
	"slices"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// TestHostedModel covers the TUI as a program hosts it.
//
// Its detach message quits the TUI. Its filter drops the terminal's cursor color and passes what does
// not quit.
//
// It readies for another terminal, which forgets the key pressed before, so a quit after it stops
// nothing even while ui.q says q quits gofi serve. The mouse forgets the drag of the progress bar
// that the terminal before started, and the bar shows the playback position again.
func TestHostedModel(t *testing.T) {
	t.Parallel()

	var stopped atomic.Bool

	// The rig shows no first run, whose dialog would keep the clicks from the progress bar.
	r := New(t, &Config{
		Settings: map[string]string{settings.QActionKey: "quit"},
		Options:  func(opts *assembly.Options) { opts.Stop = func() { stopped.Store(true) } },
	})
	hosted := r.model

	assert.Equal(t, tea.Msg(terminal.DetachMsg{}), hosted.Detach())
	assert.Equal(t, tea.Msg(tea.FocusMsg{}), hosted.Filter(tea.FocusMsg{}))
	assert.Nil(t, hosted.Filter(tea.CursorColorMsg{Color: color.White}), "the TUI draws no frame for the cursor's color")

	hosted.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	hosted.Update(live.StateMsg(designtest.State()))

	zones := hosted.Frame().Zones()
	bar := slices.IndexFunc(zones, func(zone canvas.Zone) bool {
		_, ok := zone.Tag.(player.SeekZone)

		return ok
	})
	require.GreaterOrEqual(t, bar, 0, "the frame draws the progress bar")

	idle := hosted.Frame().Plain()

	hosted.Update(tea.MouseClickMsg{X: zones[bar].Cells.Col, Y: zones[bar].Cells.Row, Button: tea.MouseLeft, Mod: 0})
	require.NotEqual(t, idle, hosted.Frame().Plain(), "a press on the progress bar starts a drag")

	quit := tea.KeyPressMsg{Code: 'q', Text: "q", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}
	hosted.Update(quit)

	hosted.Reattach()
	hosted.Filter(tea.QuitMsg{})
	assert.False(t, stopped.Load(), "the model is ready for the new terminal")
	assert.Equal(t, idle, hosted.Frame().Plain(), "the drag ends with the terminal that started it")

	hosted.Update(quit)
	hosted.Filter(tea.QuitMsg{})
	assert.True(t, stopped.Load(), "a q pressed on the new terminal quits gofi serve")
}
