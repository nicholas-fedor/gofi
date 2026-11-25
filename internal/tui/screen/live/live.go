// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Inputs is what reaches a TUI from outside it.
type Inputs struct {
	// States streams the playback snapshots, or is nil for a TUI that hears none. Each program
	// subscribes on its own.
	States playback.Subscriber
	// Settings reads the settings after each change.
	Settings settings.Reader
	// Log receives the settings reads that fail.
	Log *zerolog.Logger
	// Changes signals each change of the settings, taken before the TUI first read them so that
	// no change goes unseen.
	Changes <-chan struct{}
	// Listings delivers what the source registry lists after each change, or is nil for a TUI
	// built without a registry.
	Listings <-chan source.Listing
	// Events delivers the changes made outside the TUI, or is nil for a TUI that follows none.
	Events <-chan changes.Change
}

// Follow hands a program what reaches the TUI from outside it while the program runs, each as its
// message: a [StateMsg] for each playback snapshot, the settings' messages after each change of the
// settings, an [ask.ListedMsg] for each listing of the source registry, and the message of each change
// made outside the TUI. It returns once ctx ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - in: what reaches the TUI.
//   - send: hands a message to the program, or to the router of gofi serve's terminals, which
//     keeps what lands after the program ended for the next one.
func Follow(ctx context.Context, in *Inputs, send func(tea.Msg)) {
	var wg sync.WaitGroup

	wg.Go(func() { bridge(ctx, in.States, send) })
	wg.Go(func() { forwardSettings(ctx, in.Settings, in.Changes, send, in.Log) })
	wg.Go(func() { forwardListings(ctx, in.Listings, send) })
	wg.Go(func() { forwardChanges(ctx, in.Events, send) })

	wg.Wait()
}

// bridge forwards the latest playback state to the program until ctx is canceled or the
// controller stops.
//
// Parameters:
//   - ctx: cancellation for the subscription.
//   - states: streams the playback state, such as the controller, or nil for none.
//   - send: hands a message to the program, such as [tea.Program.Send].
func bridge(ctx context.Context, states playback.Subscriber, send func(tea.Msg)) {
	if states == nil {
		return
	}

	snapshots, err := states.Subscribe(ctx)
	if err != nil {
		return
	}

	for st := range snapshots {
		send(StateMsg(st))
	}
}

// forwardChanges hands each change made outside the TUI to the program as its message, until
// ctx ends or the subscription closes. A change of no kind the TUI knows hands nothing.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - events: the subscription to the changes, or nil for none.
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

			if msg := messageOf(&change); msg != nil {
				send(msg)
			}
		}
	}
}

// forwardListings hands each listing of the source registry to the program as an [ask.ListedMsg],
// until ctx ends or the registry closes the channel.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - listings: the registry's listings, or nil for a TUI built without a registry.
//   - send: hands a message to the program.
func forwardListings(ctx context.Context, listings <-chan source.Listing, send func(tea.Msg)) {
	if listings == nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case listing, ok := <-listings:
			if !ok {
				return
			}

			send(ask.ListedMsg{Listing: listing})
		}
	}
}
