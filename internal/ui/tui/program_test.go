// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// forwardRate is the sample rate of the forwarding tests' controller.
const forwardRate = 44100

// runController starts a playback controller over a fake sink with no sources, and returns it
// with the call that stops it, which the test's end also makes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playback.Controller: the running controller.
//   - func(): stops the controller and waits for it.
func runController(t *testing.T) (*playback.Controller, func()) {
	t.Helper()

	engine := audio.NewEngine(forwardRate)
	sink := audiotest.NewSink(engine, forwardRate, 0)
	ctrl := playback.New(sink, engine, open.New(sources.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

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

// TestBridge covers the playback state reaching the program as a stateMsg and the scrobbler's
// report as a scrobbleStatusMsg, the forwarding ending with its context, and a controller that
// has stopped forwarding nothing.
func TestBridge(t *testing.T) {
	t.Parallel()

	ctrl, stop := runController(t)
	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan tea.Msg, 1)
	reports := make(chan scrobble.Report, 1)

	var wg sync.WaitGroup

	wg.Go(func() {
		bridge(ctx, ctrl, reports, func(msg tea.Msg) {
			select {
			case got <- msg:
			case <-ctx.Done():
			}
		})
	})

	select {
	case msg := <-got:
		assert.IsType(t, stateMsg{}, msg)
	case <-time.After(5 * time.Second):
		require.Fail(t, "no state reached the program")
	}

	reports <- scrobble.Report{Stream: "", Services: nil, Entry: 7}

	var report tea.Msg

	// A state the controller publishes in the meantime goes before the report.
	for report == nil {
		select {
		case msg := <-got:
			if _, ok := msg.(scrobbleStatusMsg); ok {
				report = msg
			}
		case <-time.After(5 * time.Second):
			require.Fail(t, "no report reached the program")
		}
	}

	assert.Equal(t, scrobbleStatusMsg{Stream: "", Services: nil, Entry: 7}, report)

	cancel()
	wg.Wait()

	stop()
	bridge(t.Context(), ctrl, reports, func(tea.Msg) { assert.Fail(t, "a stopped controller sends no state") })
}

// TestRunError covers the program's exit error: a clean quit and a kill are no failure, while a
// recovered panic, which bubbletea reports as a kill, and any other error fail the run.
func TestRunError(t *testing.T) {
	t.Parallel()

	// tests lists each exit error and whether the run fails.
	tests := []struct {
		// err is the error the program returned.
		err error
		// name names the case.
		name string
		// fails reports whether the run fails.
		fails bool
	}{
		{name: "clean quit", err: nil, fails: false},
		{name: "killed", err: tea.ErrProgramKilled, fails: false},
		{name: "panic", err: fmt.Errorf("%w: %w", tea.ErrProgramKilled, tea.ErrProgramPanic), fails: true},
		{name: "other", err: errors.New("terminal gone"), fails: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := runError(tt.err)
			if !tt.fails {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.err)
		})
	}
}
