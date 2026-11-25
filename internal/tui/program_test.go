// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// forwardRate is the sample rate of the forwarding tests' controller.
const forwardRate = 44100

// runController starts a playback controller over a fake sink with no sources. It returns the
// controller with the call that stops it, which the test's end also makes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playback.Controller: the running controller.
//   - func(): stops the controller and waits for it.
func runController(t *testing.T) (*playback.Controller, func()) {
	t.Helper()

	eng := engine.NewEngine(forwardRate)
	sink := audiotest.NewSink(eng, forwardRate, 0)
	ctrl := playback.New(sink, eng, open.New(source.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, ctrl.Run(ctx)) })

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})
	t.Cleanup(stop)

	return ctrl, stop
}

// TestHostedModel covers the model as a program hosts it. Its detach message quits the TUI. Its
// filter passes what does not quit. It readies for another terminal, which forgets the key pressed
// before, so a quit after it stops nothing even while ui.q says q quits gofi serve. The mouse forgets
// the drag of the progress bar that the terminal before started.
func TestHostedModel(t *testing.T) {
	t.Parallel()

	sess, opts := sessionOptions(t, zerolog.Nop())

	// The first run's dialog would keep the clicks from the progress bar.
	_, err := sess.Settings.SetAll(t.Context(), map[string][]string{
		settings.QActionKey: {"quit"}, settings.FirstRunKey: {"false"},
	})
	require.NoError(t, err)

	var stopped atomic.Bool

	opts.Stop = func() { stopped.Store(true) }

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	hosted := hostedModel{Model: m, states: nil}

	assert.Equal(t, tea.Msg(terminal.DetachMsg{}), hosted.Detach())
	assert.Equal(t, tea.Msg(tea.FocusMsg{}), hosted.Filter(tea.FocusMsg{}))

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(live.StateMsg(designtest.State()))

	zones := m.frame().Zones()
	bar := slices.IndexFunc(zones, func(zone canvas.Zone) bool {
		_, ok := zone.Tag.(player.SeekZone)

		return ok
	})
	require.GreaterOrEqual(t, bar, 0, "the frame draws the progress bar")

	m.Update(tea.MouseClickMsg{X: zones[bar].Col, Y: zones[bar].Row, Button: tea.MouseLeft, Mod: 0})

	_, dragged := m.mouse.Dragged()
	require.True(t, dragged, "a press on the progress bar starts a drag")

	m.quit.Note(tea.KeyPressMsg{Code: 'q', Text: "q", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false})

	hosted.Reattach()
	hosted.Filter(tea.QuitMsg{})
	assert.False(t, stopped.Load(), "the model is ready for the new terminal")

	_, dragged = m.mouse.Dragged()
	assert.False(t, dragged, "the drag ends with the terminal that started it")

	m.quit.Note(tea.KeyPressMsg{Code: 'q', Text: "q", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false})
	hosted.Filter(tea.QuitMsg{})
	assert.True(t, stopped.Load(), "a q pressed on the new terminal quits gofi serve")
}
