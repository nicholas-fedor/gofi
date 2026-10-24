// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package tui

import (
	"bytes"
	"context"
	"os"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/creack/pty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Waits for a hosted TUI, which asks the terminal what it can draw before its first frame. No
// terminal answers here, so the tests wait for the TUI to take the alternate screen.
const (
	// screenTimeout bounds the waits for a hosted TUI to draw.
	screenTimeout = 10 * time.Second
	// altScreen is what a TUI writes as it takes the alternate screen.
	altScreen = "\x1b[?1049h"
)

// hostedScreen is the controlling side of a pseudo-terminal a hosted TUI draws on, whose
// output it keeps.
type hostedScreen struct {
	// drawn is what the TUI wrote.
	drawn bytes.Buffer
	// mu guards drawn.
	mu sync.Mutex
}

// ptyTerminal returns a pseudo-terminal as an attached terminal, and the screen that keeps what
// is drawn on it. Both close when the test ends.
func ptyTerminal(t *testing.T) (*tty.Terminal, *hostedScreen) {
	t.Helper()

	ptmx, side, err := pty.Open()
	require.NoError(t, err)

	screen := &hostedScreen{drawn: bytes.Buffer{}, mu: sync.Mutex{}}

	var wg sync.WaitGroup

	wg.Go(func() { screen.pump(ptmx) })

	t.Cleanup(func() {
		_ = side.Close()
		_ = ptmx.Close()
		wg.Wait()
	})

	term := &tty.Terminal{
		In: side, Out: side, Resized: nil, Env: []string{"TERM=xterm-256color"}, Size: tty.Size{Width: 120, Height: 36},
	}

	return term, screen
}

// pump keeps what the TUI draws until the terminal closes.
func (s *hostedScreen) pump(ptmx *os.File) {
	buf := make([]byte, 4096)

	for {
		n, err := ptmx.Read(buf)

		s.mu.Lock()
		s.drawn.Write(buf[:n])
		s.mu.Unlock()

		if err != nil {
			return
		}
	}
}

// waitDrawn waits until the TUI has drawn text, failing the test after screenTimeout.
func (s *hostedScreen) waitDrawn(t *testing.T, text string) {
	t.Helper()

	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return bytes.Contains(s.drawn.Bytes(), []byte(text))
	}, screenTimeout, 10*time.Millisecond, "the TUI draws %q", text)
}

// TestHostAttach covers a TUI on an attached terminal: it starts there, a second terminal takes
// it over, which ends the first with ipc.ErrReplaced, and canceling the second ends it cleanly.
func TestHostAttach(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())
	ctrl, _ := runController(t)
	host := NewHost(t.Context(), ctrl, opts, &Feeds{States: ctrl, Reports: make(chan scrobble.Report), Events: changes.NewDetachedHub()})

	first, firstScreen := ptyTerminal(t)
	second, secondScreen := ptyTerminal(t)

	firstDone := make(chan error, 1)

	go func() { firstDone <- host.Attach(t.Context(), first) }()

	firstScreen.waitDrawn(t, altScreen)

	ctx, cancel := context.WithCancel(t.Context())
	secondDone := make(chan error, 1)

	go func() { secondDone <- host.Attach(ctx, second) }()

	require.ErrorIs(t, <-firstDone, ipc.ErrReplaced)
	secondScreen.waitDrawn(t, altScreen)

	cancel()
	require.NoError(t, <-secondDone)
}

// TestHostResume covers the model a terminal opens: the one left by the terminal before while
// ui.resume is on, made ready for the new terminal, and a new one, which replaces it, while it
// is off.
func TestHostResume(t *testing.T) {
	t.Parallel()

	sess, opts := sessionOptions(t, zerolog.Nop())
	ctrl, _ := runController(t)
	host := NewHost(t.Context(), ctrl, opts, &Feeds{States: ctrl, Reports: nil, Events: changes.NewDetachedHub()})

	first, err := host.model(t.Context())
	require.NoError(t, err)

	first.model.lastKey = "q"

	again, err := host.model(t.Context())
	require.NoError(t, err)
	assert.Same(t, first, again, "the TUI opens as it was left")
	assert.Empty(t, again.model.lastKey, "the model is ready for the new terminal")

	_, err = sess.Settings.Set(t.Context(), settings.ResumeKey, []string{"false"})
	require.NoError(t, err)

	fresh, err := host.model(t.Context())
	require.NoError(t, err)
	assert.NotSame(t, first.model, fresh.model, "the TUI opens afresh")
	require.Error(t, first.model.ctx.Err(), "the model replaced stops")

	host.opts.Settings = nil
	assert.True(t, host.resumes(t.Context()), "without settings the TUI reopens as left")

	require.NoError(t, sess.Close())

	host.opts.Settings = sess.Settings
	assert.True(t, host.resumes(t.Context()), "an unread setting reopens as left")
}

// TestHostAttachFails covers a TUI that cannot start, whose failure the attach returns.
func TestHostAttachFails(t *testing.T) {
	t.Parallel()

	sess, opts := sessionOptions(t, zerolog.Nop())
	require.NoError(t, sess.Close())

	ctrl, _ := runController(t)
	host := NewHost(t.Context(), ctrl, opts, &Feeds{States: ctrl, Reports: nil, Events: changes.NewDetachedHub()})
	term, _ := ptyTerminal(t)

	require.Error(t, host.Attach(t.Context(), term))
	assert.Nil(t, host.current, "a failed TUI is forgotten")
}

// TestForwardResizes covers an attached terminal's sizes reaching the program, and the
// forwarding ending with its context.
func TestForwardResizes(t *testing.T) {
	t.Parallel()

	resized := make(chan tty.Size, 1)
	sent := make(chan any, 1)
	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { forwardResizes(ctx, resized, func(msg tea.Msg) { sent <- msg }) })

	resized <- tty.Size{Width: 90, Height: 30}
	assert.Equal(t, any(tea.WindowSizeMsg{Width: 90, Height: 30}), <-sent)

	cancel()
	wg.Wait()
}

// TestFarewellWrites covers the kitty deletes going to the terminal the program drew on.
func TestFarewellWrites(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	var out bytes.Buffer

	farewell(m, &out)
	assert.Equal(t, m.Farewell(), out.String())
}
