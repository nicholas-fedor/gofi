// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// hostedModel is the model as a program hosts it, with the playback snapshots it follows while it
// runs.
type hostedModel struct {
	*Model

	// states streams the playback snapshots while a program runs the model, such as the
	// controller does.
	states playback.Subscriber
}

// A program hosts the model.
var _ terminal.Hosted = hostedModel{Model: nil, states: nil}

// Run runs the model in a bubbletea program until the user quits or ctx is canceled, which quits
// the program as a [terminal.DetachMsg] does. The program hears what reaches the TUI from outside it: the
// playback snapshots, the settings' changes and the source registry's listings, along with the
// changes made outside the TUI and the scrobbler's reports. It runs on gofi's own terminal or on the
// terminal of a gofi that attached to gofi serve. It hears the attached terminal's resizes. On the
// way out it deletes the kitty graphics images the TUI uploaded.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - model: the model, from [New].
//   - states: streams the playback snapshots, such as the controller.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, model *Model, states playback.Subscriber, term *tty.Terminal) error {
	hosted := hostedModel{Model: model, states: states}

	return terminal.Run(ctx, hosted, term) //nolint:wrapcheck // The program names its failure itself.
}

// Detach returns the message that quits the TUI as its program's context ends, leaving gofi
// serve running.
//
// Returns:
//   - tea.Msg: a [terminal.DetachMsg].
//
//nolint:ireturn // The program takes the detach as a tea.Msg.
func (h hostedModel) Detach() tea.Msg {
	return terminal.DetachMsg{}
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
	return h.quit.Filter(msg)
}

// Follow hands send what reaches the TUI from outside it, each as the model's message. It returns
// once ctx ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - send: hands a message to the program, or to the router of gofi serve's terminals.
func (h hostedModel) Follow(ctx context.Context, send func(tea.Msg)) {
	m := h.Model

	live.Follow(ctx, &live.Inputs{
		States: h.states, Settings: m.opts.Settings, Log: &m.log, Changes: m.changes, Listings: m.listings,
		Events: m.events,
	}, send)
}

// Reattach makes the model ready for another terminal. The covers and the sixel pictures forget the
// terminal before. The mouse forgets its zones and clicks. No key has been pressed yet.
func (h hostedModel) Reattach() {
	h.reattach()
}
