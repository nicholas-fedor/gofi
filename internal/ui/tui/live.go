// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
)

// follow hands a program what reaches the TUI from outside it while the program runs, each as
// the model's message: the playback snapshots and the scrobbler's reports, which each program
// subscribes to, and each change of the settings, each listing of the source registry and each
// change made outside the TUI, which the model follows for its lifetime. It returns once ctx
// ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - model: the model, with its subscriptions.
//   - feeds: the snapshots and the reports.
//   - send: hands a message to the program, or to the router of gofi serve's terminals, which
//     keeps what lands after the program ended for the next one.
func follow(ctx context.Context, model *Model, feeds *Feeds, send func(tea.Msg)) {
	var wg sync.WaitGroup

	wg.Go(func() { bridge(ctx, feeds.States, feeds.Reports, send) })
	wg.Go(func() { forwardSettings(ctx, model.opts.Settings, model.changes, send, &model.log) })
	wg.Go(func() { forwardListings(ctx, model.listings, send) })
	wg.Go(func() { forwardChanges(ctx, model.events, send) })

	wg.Wait()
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

// forwardChanges hands each change made outside the TUI to the program as its message, until
// ctx ends or the subscription closes. A change of no kind the TUI knows hands nothing.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - events: the model's subscription to the changes, or nil for a model that follows none.
//   - send: hands a message to the program.
func forwardChanges(ctx context.Context, events <-chan changes.Change, send func(tea.Msg)) {
	if events == nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case change, ok := <-events:
			if !ok {
				return
			}

			if msg := messageOf(change); msg != nil {
				send(msg)
			}
		}
	}
}
