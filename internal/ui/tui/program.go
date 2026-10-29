// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tty"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/program"
)

// StateSubscriber streams the playback snapshots the TUI shows, as the playback controller does.
type StateSubscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// Feeds are what each program that runs the TUI follows from outside it while it runs.
type Feeds struct {
	// States are the playback snapshots, such as the controller's.
	States StateSubscriber
	// Reports are the scrobbler's reports, such as [scrobble.Feed.Reports] gives them.
	Reports <-chan scrobble.Report
}

// hostedModel is the model as a program hosts it, with the feeds it follows while it runs.
type hostedModel struct {
	*Model

	// feeds are what the model follows while a program runs it.
	feeds *Feeds
}

// The controller streams the snapshots, and a program hosts the model.
var (
	_ StateSubscriber = (*playback.Controller)(nil)
	_ program.Hosted  = hostedModel{Model: nil, feeds: nil}
)

// Run runs the model in a bubbletea program until the user quits or ctx is canceled, which quits
// the program as a detachMsg does. The program hears what reaches the TUI from outside it: the
// playback snapshots, the scrobbler's reports, the settings' changes and the source registry's
// listings, along with the changes made outside the TUI. It runs on gofi's own terminal or on the
// terminal of a gofi that attached to gofi serve. It hears the attached terminal's resizes. On the
// way out it deletes the kitty graphics images the TUI uploaded.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model, from [New].
//   - feeds: the snapshots and the reports.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, model *Model, feeds *Feeds, term *tty.Terminal) error {
	hosted := hostedModel{Model: model, feeds: feeds}

	return program.Run(ctx, hosted, term) //nolint:wrapcheck // The program names its failure itself.
}

// Detach returns the message that quits the TUI as its program's context ends, leaving gofi
// serve running.
//
// Returns:
//   - tea.Msg: a detachMsg.
//
//nolint:ireturn // The program takes the detach as a tea.Msg.
func (h hostedModel) Detach() tea.Msg {
	return detachMsg{}
}

// Filter decides, as the TUI quits, whether gofi serve stops with it. Every message but the quit
// passes untouched.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Msg: msg.
//
//nolint:ireturn // [tea.WithFilter] takes a filter that returns a tea.Msg.
func (h hostedModel) Filter(msg tea.Msg) tea.Msg {
	return quitFilter(h.Model, msg)
}

// Follow hands send what reaches the TUI from outside it, each as the model's message. It returns
// once ctx ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - send: hands a message to the program, or to the router of gofi serve's terminals.
func (h hostedModel) Follow(ctx context.Context, send func(tea.Msg)) {
	follow(ctx, h.Model, h.feeds, send)
}

// Reattach makes the model ready for another terminal. The covers and the sixel pictures forget the
// terminal before. The mouse forgets its zones and clicks. No key has been pressed yet.
func (h hostedModel) Reattach() {
	h.reattach()
}
