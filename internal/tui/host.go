// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// NewHost returns the host of gofi serve's TUI, which runs the TUI on each terminal that attaches,
// one at a time. While ui.resume is on, the TUI opens as it was left. The same model runs on each
// terminal and forgets only what belonged to the terminal before, such as the covers uploaded to
// it. With ui.resume off, each attach starts a TUI afresh. A terminal that attaches while another
// shows the TUI takes it over.
//
// Parameters:
//   - ctx: gofi serve's lifetime, which the kept model lives within.
//   - ctrl: the controller each TUI drives.
//   - opts: what each TUI works with, with Stop set to stop gofi serve.
//   - states: streams the playback snapshots each TUI shows, such as the controller.
//
// Returns:
//   - *terminal.Host: the host, with no TUI running.
func NewHost(ctx context.Context, ctrl Controls, opts *Options, states playback.Subscriber) *terminal.Host {
	build := func(ctx context.Context) (terminal.Hosted, error) {
		model, err := New(ctx, ctrl, opts)
		if err != nil {
			return nil, err
		}

		return hostedModel{Model: model, states: states}, nil
	}

	return terminal.NewHost(ctx, build, func(ctx context.Context) bool { return resumes(ctx, opts) })
}

// resumes reports whether ui.resume says the TUI opens as it was left.
//
// Parameters:
//   - ctx: bounds the read.
//   - opts: the options, with the settings and the log.
//
// Returns:
//   - bool: whether it does, as it does unless the setting reads off.
func resumes(ctx context.Context, opts *Options) bool {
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
