// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// Run turns work into a command that runs outside the update loop, under the context the TUI was
// made with, and delivers the work's message.
type Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd

// Call turns a controller call into a command that runs outside the update loop and reports its
// failure as a [CallFailedMsg], as the TUI's own controller calls report theirs.
type Call func(fn func(ctx context.Context) error) tea.Cmd

// CallFailedMsg reports a failed controller call.
type CallFailedMsg struct {
	// Err is the error the call returned.
	Err error
}

// Under returns the Run of work that runs under ctx.
//
// Parameters:
//   - ctx: the context the work runs under.
//
// Returns:
//   - Run: the runner.
func Under(ctx context.Context) Run {
	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(ctx) }
	}
}
