// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// boardSection returns the Desktop section the Desktop board shows on a system with every feature.
// The desktop check is done as the board reports it, and the board's terminals are read.
//
// It has no probe, and runs its calls at once under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the section.
//   - *settingstest.Host: the host it reads and writes through.
func boardSection(t *testing.T) (*State, *settingstest.Host) {
	t.Helper()

	host := settingstest.NewHost()
	section := New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, host, &Deps{
		Probe: nil, Terminals: settingstest.BoardTerminals{}, Platform: platform.Features{Integrations: true, Attach: true},
	})
	section.check = desktopCheck{
		check: doctor.Check{Err: nil, Name: "desktop", Detail: settingstest.BoardDesktop, Warn: ""},
		asked: true, done: true,
	}
	section.Update(section.loadTerminals()())

	return section, host
}

// TestDesktopLines covers the Desktop section's rows and its Status row. The Status row shows
// nothing before the check runs and checking while it runs. Once the check ran, the row shows its
// detail, warning, or failure.
func TestDesktopLines(t *testing.T) {
	t.Parallel()

	state, _ := boardSection(t)
	assert.Equal(t, []string{trackChangesCopy, trayCopy, autostartCopy, closeWithQCopy, resumeCopy, terminalCopy},
		settingstest.Labels(state.Lines("Desktop")))

	// tests lists desktop checks and the value the Desktop row shows.
	tests := []struct {
		name  string
		check desktopCheck
		want  pane.Value
	}{
		{"not asked", desktopCheck{check: doctor.Check{}, asked: false, done: false}, pane.NoValue()},
		{
			"running",
			desktopCheck{check: doctor.Check{}, asked: true, done: false},
			pane.TextValue(style.GlyphLoading, theme.Accent, sourcecard.CheckingCopy, theme.TextMuted),
		},
		{
			"warning",
			desktopCheck{check: doctor.Check{Warn: "no service"}, asked: true, done: true},
			pane.TextValue(style.GlyphSignIn, theme.Warning, "no service", theme.TextMuted),
		},
		{
			"failed",
			desktopCheck{check: doctor.Check{Err: errors.New("broken")}, asked: true, done: true},
			pane.TextValue(style.GlyphFailed, theme.Error, "broken", theme.TextMuted),
		},
		{
			"passed",
			desktopCheck{check: doctor.Check{Detail: "fine"}, asked: true, done: true},
			pane.TextValue(style.GlyphDone, theme.Success, "fine", theme.TextMuted),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state, _ := boardSection(t)
			state.check = tt.check

			assert.Equal(t, tt.want, state.desktopValue())
		})
	}
}

// TestCheckDesktop covers the desktop check running once, and not at all with nothing to check
// with.
func TestCheckDesktop(t *testing.T) {
	t.Parallel()

	state, _ := boardSection(t)
	state.check = desktopCheck{check: doctor.Check{}, asked: false, done: false}
	assert.Nil(t, state.checkDesktop(), "no probe checks nothing")
	assert.False(t, state.check.asked)

	state.deps.Probe = func(ctx context.Context) (string, error) { return "", errors.New("no bus") }

	checked, ok := state.checkDesktop()().(CheckMsg)
	require.True(t, ok)
	assert.NotEmpty(t, checked.check.Warn)
	assert.Nil(t, state.checkDesktop(), "the check runs once")
}

// TestShow covers what the section reads as it shows.
//
// It reads the desktop check and the terminals the first time, and nothing after that. It reads
// nothing at all on a system without the integrations.
func TestShow(t *testing.T) {
	t.Parallel()

	state := New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, settingstest.NewHost(), &Deps{
		Probe: settingstest.BoardProbe, Terminals: settingstest.BoardTerminals{},
		Platform: platform.Features{Integrations: true, Attach: true},
	})

	shown := state.Show()
	require.NotNil(t, shown)

	batch, ok := shown().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2)

	for _, read := range batch {
		_, landed := state.Update(read())
		assert.True(t, landed)
	}

	assert.Equal(t, settingstest.BoardDesktop, state.check.check.Detail)
	assert.Equal(t, "Konsole", state.terminals.preferred)
	assert.Nil(t, state.Show(), "the reads ran already")

	state = New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, settingstest.NewHost(), &Deps{
		Probe: settingstest.BoardProbe, Terminals: settingstest.BoardTerminals{},
		Platform: platform.Features{Integrations: false, Attach: true},
	})
	assert.Nil(t, state.Show(), "nothing to read without the integrations")
}

// TestDesktopLinesWithoutIntegrations covers the Desktop section on the other systems. macOS keeps
// what q does and the reopen.
//
// Windows reads that it has none, and no row takes the cursor.
func TestDesktopLinesWithoutIntegrations(t *testing.T) {
	t.Parallel()

	mac, _ := boardSection(t)
	mac.deps.Platform = platform.Features{Integrations: false, Attach: true}
	assert.Equal(t, []string{trackChangesCopy, closeWithQCopy, resumeCopy}, settingstest.Labels(mac.Lines("Desktop")))

	windows, _ := boardSection(t)
	windows.deps.Platform = platform.Features{Integrations: false, Attach: false}

	assert.Equal(t, []string{trackChangesCopy}, settingstest.Labels(windows.Lines("Desktop")))
}
