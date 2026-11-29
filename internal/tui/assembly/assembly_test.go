// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package assembly

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// adminLibrary is a source admin as the TUI's music library, which reads the music folders for the
// Sources view.
//
// No test asks it for the first run's setup.
type adminLibrary struct {
	*accountstest.SourceAdmin
	welcomedialog.Setup
}

// TestMain runs the tests away from the real home directory and the desktop's session bus, since
// the TUIs they assemble open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNewView covers the state a model starts with. It has the Albums tab open with no view in its
// place.
func TestNewView(t *testing.T) {
	t.Parallel()

	parts := newParts(t, mocks.NewMockControls(t), &Options{Log: zerolog.Nop()}, settings.Interface{})

	assert.Equal(t, panelview.TabAlbums, parts.panel.Tabs().Current(), "the model starts on the Albums tab")
	assert.False(t, parts.panel.Cover().TabHidden(), "no view shows in the Albums tab's place")
}

// TestSettingsKeepsPicksWithoutStore covers enter in the Settings view of a model without settings
// keeping the pick for the session only.
//
// The model shows the Queue board's queue at the 120x36 board's size, after the design state at
// 37x12.
func TestSettingsKeepsPicksWithoutStore(t *testing.T) {
	t.Parallel()

	none := newParts(t, mocks.NewMockControls(t), &Options{Log: zerolog.Nop()}, settings.Interface{})
	none.Screen.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	none.Screen.Update(live.StateMsg(designtest.State()))
	none.Screen.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	none.Screen.Update(live.StateMsg(designtest.QueueState()))

	press(t, none, tea.KeyPressMsg{Code: ',', Text: ","})
	press(t, none, tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Nil(t, press(t, none, tea.KeyPressMsg{Code: tea.KeyEnter}), "without a store the keep writes nothing")
}

// TestSettingsZonesWithoutTheView covers clicks, double-clicks and the wheel on the Settings
// view's zones once it closed. No view takes them.
//
// The model has real settings over a fresh database and the mouse on, at the 120x36 board's size.
// Its Settings view opened with the settings read into it before it closed.
func TestSettingsZonesWithoutTheView(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	admin := accountstest.NewSourceAdmin()
	opts := &Options{
		Log: zerolog.Nop(), Settings: settings.New(db, settings.Builtin()), Accounts: admin, Backend: admin,
		Library: adminLibrary{SourceAdmin: admin, Setup: nil},
	}
	opts.Hooks.Platform = platform.Features{Integrations: true, Attach: true}

	m := newParts(t, nil, opts, settings.Interface{Mouse: true})
	m.Screen.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Screen.Update(live.StateMsg(designtest.State()))

	for _, msg := range designtest.RunCmds(m.panel.Cover().OpenSettings(m.Screen.Size())) {
		m.Screen.Update(msg)
	}

	section := tagAt(t, m.Screen.Frame(), "Playback")
	require.Equal(t, "settings.sectionZone", fmt.Sprintf("%T", section), "the section list names Playback")

	m.panel.Cover().CloseSettings()

	for _, zone := range []any{
		section,
		pane.LineZone{Stop: 0},
		pane.PillZone{Stop: 0, Pill: 0},
		pane.StepZone{Stop: 0, By: 1},
		pane.ButtonZone{Stop: 0, Button: 0},
		appearance.ThemeRowZone{Index: 0},
	} {
		cmd, ok := pointClick(m, zone)
		assert.False(t, ok, "%T", zone)
		assert.Nil(t, cmd, "%T", zone)
	}

	_, ok := pointDoubleClick(m, appearance.ThemeRowZone{Index: 0})
	assert.False(t, ok)

	_, ok = pointScroll(m, pane.LineZone{Stop: 0}, keymap.Up)
	assert.False(t, ok)
}

// newParts assembles a TUI over opts as the TUI's New does once it has read the settings.
//
// The TUI paints with the built-in themes in gofi dark. It lists no source and shows no first run.
// Pressing q closes it.
//
// Its work runs under the test's context.
//
// Parameters:
//   - t: the test.
//   - ctrl: the controller the TUI drives, or nil for none.
//   - opts: the options.
//   - ui: the ui settings beyond the theme and the appearance, such as ui.mouse.
//
// Returns:
//   - *Parts: the parts that hold the TUI's owners.
func newParts(t *testing.T, ctrl Controls, opts *Options, ui settings.Interface) *Parts {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ui.Theme, ui.Appearance = "gofi", theme.ModeDark
	first := &Start{UI: &ui, Themes: themes, Listed: nil, Welcome: false, Quits: false}

	return Assemble(t.Context(), ctrl, opts, first)
}

// press sends a key and runs the command it returns, returning the resulting message.
//
// Parameters:
//   - t: the test.
//   - parts: the parts of the TUI.
//   - key: the key.
//
// Returns:
//   - tea.Msg: the message, or nil when the key starts no command.
func press(t *testing.T, parts *Parts, key tea.KeyPressMsg) tea.Msg {
	t.Helper()

	_, cmd := parts.Screen.Update(key)
	if cmd == nil {
		return nil
	}

	return cmd()
}

// pointClick offers a click of a zone to the views the pointer acts on, in their order.
//
// Parameters:
//   - parts: the parts of the TUI.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointClick(parts *Parts, tag any) (tea.Cmd, bool) {
	for _, each := range parts.panel.Pointers() {
		if cmd, ok := each.Click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// tagAt returns the tag of the zone under the first cell of text on a frame.
//
// Parameters:
//   - t: the test.
//   - frame: the frame.
//   - text: the text.
//
// Returns:
//   - any: the zone's tag.
func tagAt(t *testing.T, frame *canvas.Canvas, text string) any {
	t.Helper()

	for row, line := range strings.Split(frame.Plain(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			zone, marked := frame.Zones().At(canvas.Width(before), row)
			require.True(t, marked, "%q is in no zone", text)

			return zone.Tag
		}
	}

	require.Failf(t, "text not on the frame", "%q", text)

	return nil
}

// pointDoubleClick offers a double-click of a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - parts: the parts of the TUI.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointDoubleClick(parts *Parts, tag any) (tea.Cmd, bool) {
	for _, each := range parts.panel.Pointers() {
		if cmd, ok := each.DoubleClick(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// pointScroll offers a step of the wheel over a zone to the views the pointer acts on, in their
// order.
//
// Parameters:
//   - parts: the parts of the TUI.
//   - tag: the zone's tag.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the view that took it starts, or nil.
//   - bool: whether a view took it.
func pointScroll(parts *Parts, tag any, key string) (tea.Cmd, bool) {
	for _, each := range parts.panel.Pointers() {
		if cmd, ok := each.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}
