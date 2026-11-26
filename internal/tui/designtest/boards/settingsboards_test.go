// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// boardSettings returns the Settings view the Settings › Appearance board shows. It lists the
// board's themes with gofi kept on auto, fitted to the board's main panel. The cursor is moved to
// Catppuccin Mocha.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settingsview.State: the view.
func boardSettings(t *testing.T) *settingsview.State {
	t.Helper()

	state := settingsview.New(&panelview.Runtime{Ctx: t.Context(), Run: testRun(t)}, &settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: nil, Scrobble: nil, Probe: nil, Exporter: nil, KeepPick: nil,
		ServiceName: scrobble.LabelOf, Apply: func(string, string) {}, Dirs: settings.BoardDirs(),
		LogLevel: settings.BoardLogLevel, Output: settings.BoardOutput(),
		Kept: theme.Pick{Name: "gofi", Mode: theme.ModeAuto}, Themes: settings.Themes(t), Detected: theme.Dark,
	})
	state.Resize(settings.Panel())

	for range 3 {
		state.Key(keymap.Down, "")
	}

	return state
}
