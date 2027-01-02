// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// handover is the command a program runs on the terminal it lets go of.
type handover struct {
	// ctx is the context the function's work derives from.
	ctx context.Context //nolint:containedctx // The program runs its commands without a context.
	// run is the function that has the terminal meanwhile.
	run func(ctx context.Context, in prompt.Input, out io.Writer) error
	// in is the terminal's input.
	in prompt.Input
	// out is the terminal's output.
	out io.Writer
}

// A program runs a handover as it runs any command.
var _ tea.ExecCommand = (*handover)(nil)

// HandOver returns the command that hands the program's terminal to a function, such as a prompt for a
// passphrase, and takes it back once the function returns. The model gets a [tea.ResumeMsg] then, as
// it does after a suspend.
//
// The program does nothing else meanwhile, so the function has to return once its context ends. That
// context also ends once the program has to give the terminal up, such as when the gofi attached to
// gofi serve quits.
//
// Parameters:
//   - ctx: the context the function's work derives from.
//   - run: the function, which gets its context and the terminal's input and output.
//   - done: returns the message for what the function returned, or is nil for none.
//
// Returns:
//   - tea.Cmd: the command.
func HandOver(
	ctx context.Context, run func(ctx context.Context, in prompt.Input, out io.Writer) error, done tea.ExecCallback,
) tea.Cmd {
	return tea.Exec(&handover{ctx: ctx, run: run, in: os.Stdin, out: os.Stdout}, func(err error) tea.Msg {
		var outcome tea.Cmd

		if done != nil {
			outcome = func() tea.Msg { return done(err) }
		}

		// A question whose turn came as the program let go of the terminal is written now, and the
		// program has stopped waiting for its answer. The cursor's color is one more question, which has
		// the program wait again before a quit that follows.
		return tea.Sequence(tea.RequestCursorColor, func() tea.Msg { return tea.ResumeMsg{} }, outcome)()
	})
}

// Run runs the function on the terminal.
//
// Returns:
//   - error: what the function returned.
func (h *handover) Run() error {
	ctx, cancel := context.WithCancelCause(h.ctx)
	defer cancel(nil)

	in := h.in

	// The context of a TUI in gofi serve goes on when the gofi attached to it quits. The context of
	// the terminal ends then.
	if held, ok := h.in.(*input); ok {
		giveUp := func() { cancel(context.Cause(held.ctx)) }

		stop := context.AfterFunc(held.ctx, giveUp)
		defer stop()

		// The call above comes on a goroutine of its own, which can be after the function has started.
		if held.ctx.Err() != nil {
			giveUp()
		}

		in = held.release()
	}

	return h.run(ctx, in, h.out)
}

// SetStderr ignores the error output, which is that of gofi serve rather than of the terminal
// attached to it.
func (*handover) SetStderr(io.Writer) {}

// SetStdin takes the terminal's input. A reader with no file behind it has no terminal, and the
// function then reads gofi's own input.
//
// Parameters:
//   - r: the input.
func (h *handover) SetStdin(r io.Reader) {
	if in, ok := r.(prompt.Input); ok {
		h.in = in
	}
}

// SetStdout takes the terminal's output.
//
// Parameters:
//   - w: the output.
func (h *handover) SetStdout(w io.Writer) {
	h.out = w
}
