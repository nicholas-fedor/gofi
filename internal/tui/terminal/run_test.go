// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestRunError covers the program's exit errors: a clean quit and a kill are the normal end, and a
// kill after a panic or any other error fails the run.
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

// TestEndOnDone covers the end of a program as its context is canceled. The model's detach
// message comes first, and a kill follows once the program has not ended after 2 seconds. A
// program that ends on its own hears nothing.
func TestEndOnDone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		running, end := context.WithCancel(t.Context())

		var sent []tea.Msg

		killed := false
		done := make(chan struct{})

		go func() {
			defer close(done)

			endOnDone(ctx, running, func(msg tea.Msg) { sent = append(sent, msg) }, detachedMsg{},
				func() { killed = true })
		}()

		cancel()
		<-done

		assert.Equal(t, []tea.Msg{detachedMsg{}}, sent)
		assert.True(t, killed, "a program that does not quit is killed")

		end()
	})

	synctest.Test(t, func(t *testing.T) {
		running, end := context.WithCancel(t.Context())
		end()

		endOnDone(t.Context(), running, func(tea.Msg) { assert.Fail(t, "nothing is sent") }, detachedMsg{},
			func() { assert.Fail(t, "nothing is killed") })
	})
}

// TestForwardResizes covers an attached terminal's sizes reaching the program, and the forwarding
// ending with its context.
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

// TestFarewellWrites covers the model's farewell, which is written to the program's terminal.
func TestFarewellWrites(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	farewell(&fakeModel{}, &out)
	assert.Equal(t, "bye", out.String())
}
