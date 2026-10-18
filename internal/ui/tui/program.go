// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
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
	// Events tell the TUI of the changes made outside it, once Run hands them the program.
	Events *Events
}

// The controller streams the snapshots.
var _ StateSubscriber = (*playback.Controller)(nil)

// Run runs the model in a bubbletea program until the user quits or ctx is canceled. The
// program hears the playback snapshots, the scrobbler's reports, each change of the settings
// and the changes the events tell of. On the way out it deletes the kitty graphics images the
// TUI uploaded.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model, from [New].
//   - feeds: the snapshots, the reports and the events.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, model *Model, feeds *Feeds) error {
	program := tea.NewProgram(model, tea.WithContext(ctx))

	feeds.Events.attach(program.Send)

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	wg.Go(func() { bridge(ctx, feeds.States, feeds.Reports, program.Send) })
	wg.Go(func() { forwardSettings(ctx, model.opts.Settings, model.changes, program.Send, &model.log) })

	final, err := program.Run()

	cancel()
	wg.Wait()
	farewell(final)

	return runError(err)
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
//   - final: the model the program ended with.
func farewell(final tea.Model) {
	if done, ok := final.(*Model); ok {
		_, _ = os.Stdout.WriteString(done.Farewell()) //nolint:errcheck // Nothing is left to report to.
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
