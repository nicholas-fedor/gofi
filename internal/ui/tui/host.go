// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// Host runs the TUI of gofi serve on each terminal that attaches, one at a time. Each attach
// starts a TUI of its own, so a terminal never inherits another's state, such as the covers
// uploaded to it. A terminal that attaches while another shows the TUI takes it over.
type Host struct {
	// ctrl is the controller each TUI drives.
	ctrl Controls
	// opts are what each TUI works with.
	opts *Options
	// feeds are what each TUI follows.
	feeds *Feeds
	// current is the TUI that runs, or nil.
	current *hosted
	// mu guards current.
	mu sync.Mutex
}

// hosted is one attached terminal's TUI.
type hosted struct {
	// cancel stops the TUI.
	cancel context.CancelFunc
	// done closes once the TUI has stopped and given its terminal back.
	done chan struct{}
	// replaced reports whether another terminal took the TUI over.
	replaced atomic.Bool
}

// The host runs the TUI on the terminals the socket's server takes.
var _ ipc.Attacher = (*Host)(nil)

// NewHost returns the host of gofi serve's TUI.
//
// Parameters:
//   - ctrl: the controller each TUI drives.
//   - opts: what each TUI works with, with Stop set to stop gofi serve.
//   - feeds: what each TUI follows. Their events drop the changes told while no TUI runs.
//
// Returns:
//   - *Host: the host, with no TUI running.
func NewHost(ctrl Controls, opts *Options, feeds *Feeds) *Host {
	return &Host{ctrl: ctrl, opts: opts, feeds: feeds, current: nil, mu: sync.Mutex{}}
}

// Attach runs a TUI on term until the user closes it, ctx is canceled or another terminal takes
// it over. A TUI already running on another terminal stops first and gives that terminal back.
//
// Parameters:
//   - ctx: cancellation for the TUI, such as the client hanging up.
//   - term: the attached terminal.
//
// Returns:
//   - error: nil once the TUI closes, [ipc.ErrReplaced] when another terminal took it over, or
//     the TUI's failure.
func (h *Host) Attach(ctx context.Context, term *tty.Terminal) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mine := &hosted{cancel: cancel, done: make(chan struct{}), replaced: atomic.Bool{}}
	defer close(mine.done)

	h.mu.Lock()

	previous := h.current

	h.current = mine
	h.mu.Unlock()

	defer h.release(mine)

	if previous != nil {
		previous.replaced.Store(true)
		previous.cancel()
		<-previous.done
	}

	model, err := New(ctx, h.ctrl, h.opts)
	if err == nil {
		err = Run(ctx, model, h.feeds, term)
	}

	if mine.replaced.Load() {
		return ipc.ErrReplaced
	}

	return err
}

// release forgets a TUI that stopped, unless another took its place already.
//
// Parameters:
//   - stopped: the TUI.
func (h *Host) release(stopped *hosted) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.current == stopped {
		h.current = nil
	}
}
