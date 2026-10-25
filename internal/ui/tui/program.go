// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tty"
)

// StateSubscriber streams the playback snapshots the TUI shows, as the playback controller does.
type StateSubscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// Feeds are what the running TUI follows from outside it.
type Feeds struct {
	// States are the playback snapshots, such as the controller's.
	States StateSubscriber
	// Reports are the scrobbler's reports, such as [scrobble.Feed.Reports] gives them.
	Reports <-chan scrobble.Report
	// Events tell the TUI of the changes made outside it, and keep those told before Run
	// attaches the program until it runs.
	Events *changes.Hub
}

// programOptionCount is how many options a program on an attached terminal takes.
const programOptionCount = 7

// The controller streams the snapshots.
var _ StateSubscriber = (*playback.Controller)(nil)

// Run runs the model in a bubbletea program until the user quits or ctx is canceled, which
// quits the program as a detachMsg does. The program hears the playback snapshots, the
// scrobbler's reports, each change of the settings and the changes the events tell of. It runs
// on gofi's own terminal, or on the terminal of a gofi that attached to gofi serve, whose
// resizes it hears. On the way out it deletes the kitty graphics images the TUI uploaded.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model, from [New].
//   - feeds: the snapshots, the reports and the events.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, model *Model, feeds *Feeds, term *tty.Terminal) error {
	return runProgram(ctx, model, feeds, term, nil)
}

// runProgram runs the model as Run does. With a router, the model's commands and the events go
// through it, so what lands after the program ends reaches the next program that runs the
// model, and the program first takes what landed while none ran.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model.
//   - feeds: the snapshots, the reports and the events.
//   - term: the attached terminal, or nil for gofi's own.
//   - route: the router of a model that opens again as it was left, or nil.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func runProgram(ctx context.Context, model *Model, feeds *Feeds, term *tty.Terminal, route *router) error {
	// The program quits gracefully when ctx is canceled, and is killed through its own context
	// only when it does not.
	running, kill := context.WithCancel(context.WithoutCancel(ctx))
	defer kill()

	options, out, resized := programOptions(running, model, term)

	var program *tea.Program

	if route != nil {
		program = tea.NewProgram(routed{model: model, route: route}, options...)
	} else {
		program = tea.NewProgram(model, options...)
	}

	events, kept := program.Send, []tea.Msg(nil)
	if route != nil {
		events, kept = route.deliver, route.attach(program.Send)
	}

	feeds.Events.Attach(sendChanges(events))

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	wg.Go(func() { bridge(ctx, feeds.States, feeds.Reports, program.Send) })
	wg.Go(func() { forwardSettings(ctx, model.opts.Settings, model.changes, program.Send, &model.log) })
	wg.Go(func() { forwardResizes(ctx, resized, program.Send) })
	wg.Go(func() { endOnDone(ctx, running, program.Send, kill) })
	wg.Go(func() { sendAll(kept, program.Send) })
	wg.Go(feeds.Events.Replay)

	_, err := program.Run()

	if route != nil {
		route.detach()
	} else {
		feeds.Events.Detach()
	}

	kill()
	cancel()
	wg.Wait()
	farewell(model, out)

	return runError(err)
}

// programOptions returns the options of the program that runs the model: its context, the
// quit filter and, on an attached terminal, that terminal with its environment and size.
//
// Parameters:
//   - running: the program's context.
//   - model: the model.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - []tea.ProgramOption: the options.
//   - [io.Writer]: the terminal the program draws on.
//   - <-chan tty.Size: the attached terminal's sizes, or nil.
//
//nolint:nonamedreturns // The returns differ in type but read best named.
func programOptions(
	running context.Context, model *Model, term *tty.Terminal,
) (options []tea.ProgramOption, out io.Writer, resized <-chan tty.Size) {
	options = make([]tea.ProgramOption, 0, programOptionCount)
	options = append(options,
		tea.WithContext(running),
		//nolint:contextcheck // A filter has no context, and the model's own bounds what it reads.
		tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg { return quitFilter(model, msg) }),
	)

	if term == nil {
		return options, os.Stdout, nil
	}

	options = append(options,
		tea.WithInput(term.In), tea.WithOutput(term.Out), tea.WithEnvironment(term.Env),
		tea.WithWindowSize(term.Size.Width, term.Size.Height), tea.WithoutSignalHandler(),
	)

	return options, term.Out, term.Resized
}

// sendAll hands msgs to the program in order, once it runs.
//
// Parameters:
//   - msgs: the messages.
//   - send: hands a message to the program, such as [tea.Program.Send].
func sendAll(msgs []tea.Msg, send func(tea.Msg)) {
	for _, msg := range msgs {
		send(msg)
	}
}

// bridge forwards the latest playback state and the scrobbler's latest report to the program
// until ctx is canceled or the controller stops.
//
// Parameters:
//   - ctx: cancellation for the subscription.
//   - states: streams the playback state, such as the controller.
//   - reports: the scrobbler's reports, such as [scrobble.Feed.Reports] gives them.
//   - send: hands a message to the program, such as [tea.Program.Send].
func bridge(ctx context.Context, states StateSubscriber, reports <-chan scrobble.Report, send func(tea.Msg)) {
	snapshots, err := states.Subscribe(ctx)
	if err != nil {
		return
	}

	for {
		select {
		case st, ok := <-snapshots:
			if !ok {
				return
			}

			send(stateMsg(st))
		case report := <-reports:
			send(scrobbleStatusMsg(report))
		}
	}
}

// farewell deletes the kitty graphics images the TUI uploaded, which live in the terminal until
// deleted. The screen is the shell's again by then, so the deletes are all gofi writes to it.
//
// Parameters:
//   - model: the model the program ran.
//   - out: the terminal the program drew on.
func farewell(model *Model, out io.Writer) {
	_, _ = io.WriteString(out, model.Farewell()) //nolint:errcheck // Nothing is left to report to.
}

// forwardResizes hands each size an attached terminal reports to the program until ctx is
// canceled.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - resized: the sizes, or nil for gofi's own terminal, whose size the program follows itself.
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

// runError turns the program's exit error into the run's result. A killed program is the normal
// quit path, unless bubbletea killed it after recovering from a panic, which fails the run.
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
