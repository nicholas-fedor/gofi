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
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// stateFeed hands each subscriber one playback snapshot, and closes its channel as the
// subscription ends.
type stateFeed struct {
	// st is the snapshot.
	st playback.State
}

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

// TestHostedModel covers the TUI as a program hosts it. Its detach message quits the TUI. Its
// filter passes what does not quit. It readies for another terminal, which forgets the key pressed
// before, so a quit after it stops nothing even while ui.q says q quits gofi serve. The mouse forgets
// the drag of the progress bar that the terminal before started, so the bar shows the playback
// position again.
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

	hosted, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	assert.Equal(t, tea.Msg(terminal.DetachMsg{}), hosted.Detach())
	assert.Equal(t, tea.Msg(tea.FocusMsg{}), hosted.Filter(tea.FocusMsg{}))

	hosted.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	hosted.Update(live.StateMsg(designtest.State()))

	zones := hosted.Frame().Zones()
	bar := slices.IndexFunc(zones, func(zone canvas.Zone) bool {
		_, ok := zone.Tag.(player.SeekZone)

		return ok
	})
	require.GreaterOrEqual(t, bar, 0, "the frame draws the progress bar")

	idle := hosted.Frame().Plain()

	hosted.Update(tea.MouseClickMsg{X: zones[bar].Col, Y: zones[bar].Row, Button: tea.MouseLeft, Mod: 0})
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

// Subscribe hands the snapshot on a channel that closes as ctx ends.
//
// Parameters:
//   - ctx: the subscription's lifetime.
//
// Returns:
//   - <-chan playback.State: the snapshot.
//   - error: nil.
func (f stateFeed) Subscribe(ctx context.Context) (<-chan playback.State, error) {
	states := make(chan playback.State, 1)
	states <- f.st

	go func() {
		<-ctx.Done()
		close(states)
	}()

	return states, nil
}

// TestProgramFollows covers what reaches the TUI from outside it while a program runs it.
//
// The playback snapshots, the source registry's listings and the changes made outside the TUI each
// arrive as their message, until the program's context ends.
func TestProgramFollows(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())
	bus := changes.NewBus()
	opts.Events = bus

	prog, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	prog.in.States = stateFeed{st: designtest.State()}

	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan tea.Msg)
	done := make(chan struct{})

	go func() {
		prog.Follow(ctx, func(msg tea.Msg) {
			select {
			case got <- msg:
			case <-ctx.Done():
			}
		})
		close(done)
	}()

	// kindOf names the kind of a message the program hears, or "" for one the test ignores.
	kindOf := func(msg tea.Msg) string {
		switch msg := msg.(type) {
		case live.StateMsg:
			return "snapshot"
		case ask.ListedMsg:
			return "listing"
		case live.SearchMsg:
			if msg.Key == "server:1" {
				return "change"
			}
		default:
			// The settings' messages and other changes are not this test's.
		}

		return ""
	}

	heard := map[string]bool{}

	// hear records the kinds of the messages that arrive until every kind in want was heard, in any
	// order, and fails the test after 5 seconds.
	hear := func(want ...string) {
		t.Helper()

		deadline := time.After(5 * time.Second)

		for !hasAll(heard, want) {
			select {
			case msg := <-got:
				heard[kindOf(msg)] = true
			case <-deadline:
				require.Failf(t, "no message", "the program hears %v, and heard %v", want, heard)
			}
		}
	}

	hear("snapshot", "listing")

	bus.SearchChanged("server:1", false)
	hear("change")

	cancel()
	<-done
}

// hasAll reports whether every kind in want is in heard.
//
// Parameters:
//   - heard: the kinds heard so far.
//   - want: the kinds to hear.
//
// Returns:
//   - bool: whether each was heard.
func hasAll(heard map[string]bool, want []string) bool {
	for _, kind := range want {
		if !heard[kind] {
			return false
		}
	}

	return true
}
