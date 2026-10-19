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

// Host runs the TUI of gofi serve on each terminal that attaches, one at a time. While
// ui.resume is on, the TUI opens as it was left: the same model runs on each terminal, which
// forgets only what belonged to the terminal before, such as the covers uploaded to it. With
// ui.resume off, each attach starts a TUI afresh. A terminal that attaches while another shows
// the TUI takes it over.
type Host struct {
	// ctx is gofi serve's lifetime, which each model's derives from.
	ctx context.Context //nolint:containedctx // The model outlives each attach, as gofi serve does.
	// ctrl is the controller each TUI drives.
	ctrl Controls
	// opts are what each TUI works with.
	opts *Options
	// feeds are what each TUI follows.
	feeds *Feeds
	// current is the TUI that runs, or nil.
	current *hosted
	// kept is the model the last TUI ran, or nil before the first.
	kept *keptModel
	// mu guards current.
	mu sync.Mutex
}

// keptModel is a model kept between attaches, with what it needs to run again.
type keptModel struct {
	// model is the model.
	model *Model
	// route hands the model what lands between its programs.
	route *router
	// stop ends the model's context.
	stop context.CancelFunc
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

// resumeSetting is whether the TUI of gofi serve opens as it was left.
const resumeSetting = "ui.resume"

// The host runs the TUI on the terminals the socket's server takes.
var _ ipc.Attacher = (*Host)(nil)

// NewHost returns the host of gofi serve's TUI.
//
// Parameters:
//   - ctx: gofi serve's lifetime, which the kept model lives within.
//   - ctrl: the controller each TUI drives.
//   - opts: what each TUI works with, with Stop set to stop gofi serve.
//   - feeds: what each TUI follows. Their events drop the changes told while no TUI runs.
//
// Returns:
//   - *Host: the host, with no TUI running.
func NewHost(ctx context.Context, ctrl Controls, opts *Options, feeds *Feeds) *Host {
	return &Host{ctx: ctx, ctrl: ctrl, opts: opts, feeds: feeds, current: nil, kept: nil, mu: sync.Mutex{}}
}

// Attach runs the TUI on term until the user closes it, ctx is canceled or another terminal
// takes it over. A TUI already running on another terminal stops first and gives that terminal
// back. The TUI opens as it was left while ui.resume is on, and afresh otherwise.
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

	kept, err := h.model(ctx)
	if err == nil {
		err = runProgram(ctx, kept.model, h.feeds, term, kept.route)
	}

	if mine.replaced.Load() {
		return ipc.ErrReplaced
	}

	return err
}

// model returns the model the next TUI runs: the one kept, made ready for a new terminal, while
// ui.resume is on, or a new one, which replaces it. Only one attach runs at a time, so nothing
// else touches the kept model meanwhile.
//
// Parameters:
//   - ctx: bounds the read of ui.resume.
//
// Returns:
//   - *keptModel: the model.
//   - error: the failure of a new model.
func (h *Host) model(ctx context.Context) (*keptModel, error) {
	if h.kept != nil && h.resumes(ctx) {
		h.kept.model.reattach()

		return h.kept, nil
	}

	// The model outlives the attach, as gofi serve does, so its context derives from gofi
	// serve's.
	modelCtx, stop := context.WithCancel(h.ctx)

	model, err := New(modelCtx, h.ctrl, h.opts) //nolint:contextcheck // The model outlives ctx.
	if err != nil {
		stop()

		return nil, err
	}

	if h.kept != nil {
		h.kept.stop()
	}

	h.kept = &keptModel{model: model, route: newRouter(), stop: stop}

	return h.kept, nil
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

// resumes reports whether ui.resume says the TUI opens as it was left.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - bool: whether it does, as it does unless the setting reads off.
func (h *Host) resumes(ctx context.Context) bool {
	if h.opts.Settings == nil {
		return true
	}

	on, err := h.opts.Settings.Bool(ctx, resumeSetting)
	if err != nil {
		h.opts.Log.Warn().Err(err).Msg("could not read whether the TUI reopens as it was left")

		return true
	}

	return on
}
