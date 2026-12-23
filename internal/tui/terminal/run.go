// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// Hosted is a model a program runs, with what only the model knows about running it.
type Hosted interface {
	tea.Model

	// Follow hands send what the model follows from outside it until ctx ends.
	Follow(ctx context.Context, send func(tea.Msg))
	// Filter is the program's filter of every message, such as one that acts as the program quits.
	Filter(msg tea.Msg) tea.Msg
	// Detach returns the message that quits the program as its context ends. A program that
	// quits on it is not killed.
	Detach() tea.Msg
	// Farewell returns what the program writes to its terminal on the way out, such as the deletes
	// of the pictures it uploaded.
	Farewell() string
	// Reattach readies a model kept between terminals for the next one.
	Reattach()
}

// optionCount is the most options a program takes. Those are its context and filter, and an attached
// terminal's input, output, environment, size, and signal handling.
const optionCount = 7

// Run runs a model in a bubbletea program until it quits or ctx is canceled.
//
// A cancellation quits the program as the model's detach message does. The program hears what the
// model follows from outside it. It runs on gofi's own terminal or on the terminal of a gofi that
// attached to gofi serve, and hears that terminal's resizes. On the way out it writes the model's
// farewell.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, model Hosted, term *tty.Terminal) error {
	return runProgram(ctx, model, term, nil)
}

// runProgram runs the model as [Run] does.
//
// With a router, the model's commands and what the program follows go through it. The router
// delivers what arrives after the program ends to the next program that runs the model. The program
// first takes what arrived while none ran.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model.
//   - term: the attached terminal, or nil for gofi's own.
//   - route: the router of a model that opens again as it was left, or nil.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func runProgram(ctx context.Context, model Hosted, term *tty.Terminal, route *router) error {
	// The program quits on the model's detach message when the context is canceled. It is killed
	// through its own context only when it does not.
	running, kill := context.WithCancel(context.WithoutCancel(ctx))
	defer kill()

	options, out, resized := programOptions(ctx, running, model, term)

	var program *tea.Program

	if route != nil {
		program = tea.NewProgram(routed{model: model, route: route}, options...)
	} else {
		program = tea.NewProgram(model, options...)
	}

	send, kept := program.Send, []tea.Msg(nil)
	if route != nil {
		send, kept = route.deliver, route.attach(program.Send)
	}

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	wg.Go(func() { model.Follow(ctx, send) })
	wg.Go(func() { forwardResizes(ctx, resized, program.Send) })
	wg.Go(func() { endOnDone(ctx, running, program.Send, model.Detach(), kill) })
	wg.Go(func() { sendAll(kept, program.Send) })

	_, err := program.Run()

	if route != nil {
		route.detach()
	}

	kill()
	cancel()
	wg.Wait()
	farewell(model, out)

	return runError(err)
}

// programOptions returns the options of the program that runs the model. Those are its context, the
// model's filter, and, on an attached terminal, that terminal with its environment and size. The
// program reads a terminal through an input that makes every mouse report readable. It writes to an
// attached one through an output whose writes end once the terminal has to be given up.
//
// Parameters:
//   - ctx: ends once the program has to give the terminal up.
//   - running: the program's context.
//   - model: the model.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - options: the options.
//   - out: the terminal the program draws on.
//   - resized: the attached terminal's sizes, or nil.
//
//nolint:nonamedreturns // The returns differ in type but read best named.
func programOptions(
	ctx, running context.Context, model Hosted, term *tty.Terminal,
) (options []tea.ProgramOption, out io.Writer, resized <-chan tty.Size) {
	options = make([]tea.ProgramOption, 0, optionCount)
	options = append(options,
		tea.WithContext(running),
		tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg { return model.Filter(msg) }),
	)

	if term == nil {
		// A program given no input reads the standard input, or opens the terminal itself when the
		// standard input is none.
		if readsTerminal(os.Stdin) {
			options = append(options, tea.WithInput(newInput(ctx, os.Stdin)))
		}

		return options, os.Stdout, nil
	}

	out = newOutput(ctx, term.Out)
	options = append(options,
		tea.WithInput(newInput(ctx, term.In)), tea.WithOutput(out), tea.WithEnvironment(term.Env),
		tea.WithWindowSize(term.Size.Width, term.Size.Height), tea.WithoutSignalHandler(),
	)

	return options, out, term.Resized
}

// sendAll passes the messages to the program in order, once it runs.
//
// Parameters:
//   - msgs: the messages.
//   - send: hands a message to the program, such as [tea.Program.Send].
func sendAll(msgs []tea.Msg, send func(tea.Msg)) {
	for _, msg := range msgs {
		send(msg)
	}
}

// farewell writes the model's farewell to the program's terminal. The screen is the shell's again
// by then.
//
// Parameters:
//   - model: the model the program ran.
//   - out: the program's terminal.
func farewell(model Hosted, out io.Writer) {
	_, _ = io.WriteString(out, model.Farewell()) //nolint:errcheck // Nothing is left to report to.
}

// forwardResizes hands each size an attached terminal reports to the program until ctx is
// canceled.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - resized: the sizes. It is nil for gofi's own terminal because the program follows that size
//     itself.
//   - send: hands a message to the program, such as [tea.Program.Send].
func forwardResizes(ctx context.Context, resized <-chan tty.Size, send func(tea.Msg)) {
	for {
		select {
		case <-ctx.Done():
			return
		case size := <-resized:
			send(tea.WindowSizeMsg{Width: size.Width, Height: size.Height})
		}
	}
}

// endOnDone quits the program once the context is canceled, by sending the model's detach message.
// It kills the program when it has not quit after 2 seconds, and returns once the program has
// ended.
//
// Parameters:
//   - ctx: the cancellation the program follows.
//   - running: canceled once the program has ended.
//   - send: hands a message to the program, such as [tea.Program.Send].
//   - detach: the model's detach message.
//   - kill: kills the program.
func endOnDone(ctx, running context.Context, send func(tea.Msg), detach tea.Msg, kill func()) {
	select {
	case <-running.Done():
		return
	case <-ctx.Done():
	}

	send(detach)

	timer := time.NewTimer(tty.LeaveTime)
	defer timer.Stop()

	select {
	case <-running.Done():
	case <-timer.C:
		kill()
	}
}

// runError turns the program's exit error into the run's result. A killed program is the normal
// quit path. A kill bubbletea makes after recovering from a panic fails the run.
//
// Parameters:
//   - err: the error [tea.Program.Run] returned, or nil.
//
// Returns:
//   - error: nil for a clean quit, or the wrapped failure.
func runError(err error) error {
	if err == nil || (errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, tea.ErrProgramPanic)) {
		return nil
	}

	return fmt.Errorf("run tui: %w", err)
}
