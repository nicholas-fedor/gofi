// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestNewOptions covers the settings and options a rig builds the TUI with:
//   - ui.mouse off leaves the mouse to the terminal.
//   - The window title names gofi while nothing plays.
//   - The keeper the options hand over reads the themes directory again for a theme the TUI does
//     not know.
func TestNewOptions(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		keeper := &ThemeKeeper{}

		r := New(t, &Config{
			Settings: map[string]string{"ui.mouse": "false"},
			Options:  func(opts *assembly.Options) { opts.ThemeFiles = keeper },
		})
		r.Size(37, 12)

		assert.Equal(t, tea.MouseModeNone, r.View().MouseMode)
		assert.Equal(t, "gofi", r.View().WindowTitle)

		r.Send(live.SettingsMsg{Pick: theme.Pick{Name: "unknown", Mode: theme.ModeDark}})
		assert.Equal(t, 1, keeper.Loads)
	})
}
