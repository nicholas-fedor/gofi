// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Run shows a desktop notification for each new track of states until it closes or ctx is
// canceled.
//
// Parameters:
//   - ctx: cancellation for the notifications.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: a failure wrapping [sessionbus.ErrUnreachable] when the session has no bus, or
//     [sessionbus.ErrLost] once its connection closes.
func (n *Notifier) Run(ctx context.Context, states <-chan playback.State) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("notifications: %w", err)
	}

	defer func() { _ = conn.Close() }()

	err = newWatcher(newDesktop(conn), n.cfg, n.log).watch(ctx, states, conn.Context().Done())
	if err != nil {
		return fmt.Errorf("notifications: %w", err)
	}

	return nil
}

// Probe reports whether the session bus and its notification service answer.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - string: the service's name and version, such as dunst 1.11.0.
//   - error: a failure wrapping [sessionbus.ErrUnreachable] or [ErrNoService].
func Probe(ctx context.Context) (string, error) {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return "", fmt.Errorf("probe notifications: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return newDesktop(conn).server(ctx)
}
