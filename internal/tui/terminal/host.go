// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// Host runs the model of gofi serve on each terminal that attaches, one at a time.
//
// While the model's owner says the model opens as it was left, the same model runs on each
// terminal, forgetting only what belonged to the terminal before. Otherwise each attach starts a
// model afresh. A terminal that attaches while another shows the model takes it over.
type Host struct {
	// ctx is the lifetime of gofi serve, which each model's context derives from.
	ctx context.Context //nolint:containedctx // The model outlives each attach, as gofi serve does.
	// build returns a new model.
	build func(ctx context.Context) (Hosted, error)
	// resumes reports whether the next terminal runs the model kept.
	resumes func(ctx context.Context) bool
	// current is the terminal's program that runs, or nil.
	current *attached
	// kept is the model the last program ran, or nil before the first.
	kept *keptModel
	// mu guards current.
	mu sync.Mutex
}

// keptModel is a model kept between attaches, with what it needs to run again.
type keptModel struct {
	// model is what each attach runs again.
	model Hosted
	// route hands the model what lands between its programs.
	route *router
	// stop ends the model's context.
	stop context.CancelFunc
}

// attached is one attached terminal's program.
type attached struct {
	// cancel stops the program.
	cancel context.CancelFunc
	// done closes once the program has stopped and given its terminal back.
	done chan struct{}
	// replaced reports whether another terminal took the model over.
	replaced atomic.Bool
}

// The host runs the model on the terminals the socket's server takes.
var _ tty.Attacher = (*Host)(nil)

// NewHost returns the host that runs the model of gofi serve.
//
// Parameters:
//   - ctx: the lifetime of gofi serve, which each model's context derives from.
//   - build: returns a new model, whose context derives from the one it is given.
//   - resumes: reports whether the next terminal runs the model kept rather than a new one.
//
// Returns:
//   - *Host: the host, with nothing running.
func NewHost(
	ctx context.Context, build func(ctx context.Context) (Hosted, error), resumes func(ctx context.Context) bool,
) *Host {
	return &Host{ctx: ctx, build: build, resumes: resumes, current: nil, kept: nil, mu: sync.Mutex{}}
}

// Attach runs the model on term until it quits or ctx is canceled. It also stops when another
// terminal takes the model over. A program already running on another terminal stops first and
// gives that terminal back.
//
// Parameters:
//   - ctx: cancellation for the program, such as the client hanging up.
//   - term: the attached terminal.
//
// Returns:
//   - error: nil once the program quits, [tty.ErrReplaced] when another terminal took the model
//     over, or the program's failure.
func (h *Host) Attach(ctx context.Context, term *tty.Terminal) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mine := &attached{cancel: cancel, done: make(chan struct{}), replaced: atomic.Bool{}}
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
		err = runProgram(ctx, kept.model, term, kept.route)
	}

	if mine.replaced.Load() {
		return tty.ErrReplaced
	}

	return err
}

// model returns the model the next program runs.
//
// While resumes says so, that is the one kept, made ready for a new terminal. Otherwise it is a new
// one, which replaces it. Only one attach runs at a time, so nothing else touches the kept model
// meanwhile.
//
// Parameters:
//   - ctx: bounds the resume check.
//
// Returns:
//   - *keptModel: the model.
//   - error: the failure of a new model.
func (h *Host) model(ctx context.Context) (*keptModel, error) {
	if h.kept != nil && h.resumes(ctx) {
		h.kept.model.Reattach()

		return h.kept, nil
	}

	// The model lasts longer than the attach. Its context derives from the context of gofi serve
	// for that reason.
	modelCtx, stop := context.WithCancel(h.ctx)

	model, err := h.build(modelCtx) //nolint:contextcheck // The model outlives ctx.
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

// release forgets a program that stopped, unless another took its place already.
//
// Parameters:
//   - stopped: the program.
func (h *Host) release(stopped *attached) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.current == stopped {
		h.current = nil
	}
}
