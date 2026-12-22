// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/screen"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// Program is the TUI as a program runs it, the root model with what reaches it from outside.
type Program struct {
	*screen.Model

	// in are the playback snapshots, the settings' changes, the source registry's listings, the
	// changes made outside the TUI, and the notifications, which the program hears while it runs.
	in live.Inputs
}

// A program hosts the TUI.
var _ terminal.Hosted = (*Program)(nil)

// New returns the TUI.
//
// It reads the "ui" settings, the themes the user imported, and whether the first run shows. It lists
// the sources the registry holds as it starts.
//
// It follows the settings from before it reads them, so [Run] forwards every later change. Controller
// calls run with ctx, outside the update loop, and the requests made of the sources run under
// contexts derived from it.
//
// Parameters:
//   - ctx: the context controller calls run with, the root of the source requests, and the
//     lifetime of the settings' change signal.
//   - ctrl: the controller the TUI drives.
//   - opts: the source registry, the libraries, and the settings.
//
// Returns:
//   - *Program: the TUI. It shows the first run when gofi has no music folders and no servers.
//   - error: the theme or settings failure.
func New(ctx context.Context, ctrl assembly.Controls, opts *assembly.Options) (*Program, error) {
	// The TUI follows every setting, since the Settings view shows the value of each.
	settingChanges := opts.Settings.Changes(ctx)

	first, err := assembly.ReadStart(ctx, opts)
	if err != nil {
		return nil, err //nolint:wrapcheck // The reads name what failed themselves.
	}

	parts := assembly.Assemble(ctx, ctrl, opts, first)
	own := parts.Options
	in := live.Inputs{
		States: nil, Settings: own.Settings, Log: &own.Log, Changes: settingChanges, Listings: nil, Events: nil,
		Notices: own.Notices,
	}

	in.Listings = own.Sources.Subscribe(ctx)
	if own.Events != nil {
		in.Events = own.Events.Subscribe(ctx)
	}

	return &Program{Model: parts.Screen, in: in}, nil
}

// NewHost returns the host of the TUI of gofi serve.
//
// The host runs the TUI on one terminal at a time. While ui.resume is on, the TUI opens as it was
// left. The same TUI runs on each terminal and forgets only what belonged to the terminal before,
// such as the covers uploaded to it.
//
// With ui.resume off, each attach starts a TUI afresh. A terminal that attaches while another shows
// the TUI takes it over.
//
// Parameters:
//   - ctx: the lifetime of gofi serve, which bounds the kept TUI.
//   - ctrl: the controller each TUI drives.
//   - opts: what each TUI works with, whose Stop stops gofi serve.
//   - states: streams the playback snapshots each TUI shows, such as the controller.
//
// Returns:
//   - *terminal.Host: the host, with no TUI running.
func NewHost(
	ctx context.Context, ctrl assembly.Controls, opts *assembly.Options, states playback.Subscriber,
) *terminal.Host {
	open := func(ctx context.Context) (terminal.Hosted, error) {
		prog, err := New(ctx, ctrl, opts)
		if err != nil {
			return nil, err
		}

		prog.in.States = states

		return prog, nil
	}

	return terminal.NewHost(ctx, open, func(ctx context.Context) bool { return resumes(ctx, opts) })
}

// Run runs the TUI in a bubbletea program until the user quits or ctx is canceled. A cancellation
// quits the program as a [terminal.DetachMsg] does.
//
// The program hears what comes to the TUI from outside it. That is the playback snapshots, the
// settings' changes, and the source registry's listings, along with the changes made outside the
// TUI, the scrobbler's reports, and the notifications for the terminal.
//
// It runs on gofi's own terminal or on the terminal of a gofi that attached to gofi serve, and
// hears the attached terminal's resizes.
//
// On the way out it deletes the kitty graphics images the TUI uploaded.
//
// Parameters:
//   - ctx: cancellation for the program and what it follows.
//   - prog: the TUI, from [New].
//   - states: streams the playback snapshots, such as the controller.
//   - term: the attached terminal, or nil for gofi's own.
//
// Returns:
//   - error: nil for a clean quit, or the program's failure.
func Run(ctx context.Context, prog *Program, states playback.Subscriber, term *tty.Terminal) error {
	hosted := *prog

	hosted.in.States = states

	return terminal.Run(ctx, &hosted, term) //nolint:wrapcheck // The program names its failure itself.
}

// Follow hands send what reaches the TUI from outside it, each as the model's message, and returns
// once ctx ends, with every forwarding stopped.
//
// Parameters:
//   - ctx: cancellation for the forwarding, which ends with the program.
//   - send: hands a message to the program, or to the router of the terminals of gofi serve.
func (p *Program) Follow(ctx context.Context, send func(tea.Msg)) {
	live.Follow(ctx, &p.in, send)
}

// resumes reports whether ui.resume says the TUI opens as it was left.
//
// Parameters:
//   - ctx: bounds the read.
//   - opts: the options, with the settings and the log.
//
// Returns:
//   - bool: whether it does.
func resumes(ctx context.Context, opts *assembly.Options) bool {
	if opts.Settings == nil {
		return true
	}

	on, err := settings.Get(ctx, opts.Settings, settings.Resume)
	if err != nil {
		opts.Log.Warn().Err(err).Msg("could not read whether the TUI reopens as it was left")

		return true
	}

	return on
}
