// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Inputs is what reaches a TUI from outside it.
type Inputs struct {
	// States streams the playback snapshots, or is nil for a TUI that hears none, and each program
	// subscribes on its own.
	States playback.Subscriber
	// Settings reads the settings after each change.
	Settings settings.Reader
	// Log receives the settings reads that fail.
	Log *zerolog.Logger
	// Changes signals each change of the settings. It is taken before the TUI first reads them, so
	// that the TUI misses no change.
	Changes <-chan struct{}
	// Listings delivers what the source registry lists after each change, or is nil for a TUI built
	// without a registry.
	Listings <-chan source.Listing
	// Events delivers the changes made outside the TUI, or is nil for a TUI that follows none.
	Events <-chan changes.Change
	// Notices are the notifications for the terminal, or nil for a TUI that shows none. Each
	// program subscribes on its own. A kept TUI gets none while no terminal shows it.
	Notices *changes.Notices
}

// StateMsg delivers a new playback snapshot.
type StateMsg playback.State

// ScrobbleMsg delivers the scrobbler's latest report.
type ScrobbleMsg scrobble.Report

// NoticeMsg delivers a notification for the terminal to show.
type NoticeMsg changes.Notice

// SettingsMsg reports the theme and appearance the settings hold after a change of the settings,
// such as through gofi config set, which the running gofi writes itself.
type SettingsMsg struct {
	// Pick is the theme and appearance the settings hold now.
	Pick theme.Pick
}

// QuitsMsg reports the ui.q setting after a change of the settings, such as through the Settings
// view or gofi config set.
type QuitsMsg struct {
	// Quits reports whether q quits gofi serve rather than closing the TUI.
	Quits bool
}

// SearchMsg reports that a gofi source command put a source in search or took it out.
type SearchMsg struct {
	// Key is the source.
	Key string
	// On reports whether a search of every source now includes it.
	On bool
}

// ListingsMsg reports that a source's listings changed behind the TUI. Either gofi made a new copy of
// a music server's listings, or names sort without other articles than before.
type ListingsMsg struct {
	// Key is the source, or "" for every source.
	Key string
}

// Follow passes a program what comes to the TUI from outside it while the program runs, each as its
// message:
//   - a [StateMsg] for each playback snapshot.
//   - the settings' messages after each change of the settings.
//   - an [ask.ListedMsg] for each listing of the source registry.
//   - the message of each change made outside the TUI.
//   - a [NoticeMsg] for each notification for the terminal.
//
// It returns once ctx ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - in: what reaches the TUI.
//   - send: hands a message to the program, or to the router of the terminals of gofi serve, which
//     keeps what arrives after the program ended for the next one.
func Follow(ctx context.Context, in *Inputs, send func(tea.Msg)) {
	var wg sync.WaitGroup

	wg.Go(func() { bridge(ctx, in.States, send) })
	wg.Go(func() { forwardSettings(ctx, in.Settings, in.Changes, send, in.Log) })
	wg.Go(func() { forwardListings(ctx, in.Listings, send) })
	wg.Go(func() { forwardChanges(ctx, in.Events, send) })
	wg.Go(func() { forwardNotices(ctx, in.Notices, send) })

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

// forwardChanges hands each change made outside the TUI to the program as its message, until ctx
// ends or the subscription closes. A change of no kind the TUI knows hands nothing on.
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

// forwardNotices hands each notification for the terminal to the program as a [NoticeMsg], until ctx
// ends.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - notices: the notifications, or nil for none.
//   - send: hands a message to the program.
func forwardNotices(ctx context.Context, notices *changes.Notices, send func(tea.Msg)) {
	if notices == nil {
		return
	}

	shown := notices.Subscribe(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case notice := <-shown:
			send(NoticeMsg(notice))
		}
	}
}

// messageOf returns the message a change made outside the TUI hands the program.
//
// Parameters:
//   - change: the change.
//
// Returns:
//   - tea.Msg: the message, or nil for a change of no kind the TUI knows.
//
//nolint:ireturn // One case per change kind, each a message of its own type, as bubbletea takes them.
func messageOf(change *changes.Change) tea.Msg {
	switch change.Kind {
	case changes.KindFavorites, changes.KindHistory, changes.KindPlaylists, changes.KindStations:
		return ask.ChangedMsg{Kind: change.Kind}
	case changes.KindProgress:
		return ask.ScanProgressMsg{Percent: change.Percent, Running: change.Running}
	case changes.KindScanned:
		return ask.ScannedMsg{Err: nil, Changed: change.Changed}
	case changes.KindSearch:
		return SearchMsg{Key: change.Key, On: change.On}
	case changes.KindWatch:
		return ask.WatchMsg{Status: change.Watch}
	case changes.KindScrobble:
		return ScrobbleMsg(change.Scrobble)
	case changes.KindMirrored, changes.KindArticles:
		return ListingsMsg{Key: change.Key}
	default:
		return nil
	}
}
