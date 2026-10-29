// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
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

	engine := audio.NewEngine(forwardRate)
	sink := audiotest.NewSink(engine, forwardRate, 0)
	ctrl := playback.New(sink, engine, open.New(source.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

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
// report as a scrobbleStatusMsg. It covers the forwarding ending with its context. A controller
// that has stopped forwards nothing.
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

// TestHostedModel covers the model as a program hosts it. Its detach message quits the TUI. Its
// filter passes what does not quit. It readies for another terminal.
func TestHostedModel(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	hosted := hostedModel{Model: m, feeds: nil}

	assert.Equal(t, tea.Msg(detachMsg{}), hosted.Detach())
	assert.Equal(t, tea.Msg(tea.FocusMsg{}), hosted.Filter(tea.FocusMsg{}))

	m.lastKey = "q"

	hosted.Reattach()
	assert.Empty(t, m.lastKey, "the model is ready for the new terminal")
}
