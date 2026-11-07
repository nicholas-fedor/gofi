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

// TestHostedModel covers the model as a program hosts it. Its detach message quits the TUI. Its
// filter passes what does not quit. It readies for another terminal.
func TestHostedModel(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	hosted := hostedModel{Model: m, states: nil}

	assert.Equal(t, tea.Msg(detachMsg{}), hosted.Detach())
	assert.Equal(t, tea.Msg(tea.FocusMsg{}), hosted.Filter(tea.FocusMsg{}))

	m.lastKey = "q"

	hosted.Reattach()
	assert.Empty(t, m.lastKey, "the model is ready for the new terminal")
}
