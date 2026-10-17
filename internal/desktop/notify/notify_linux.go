// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
)

// Run shows a desktop notification for each new track until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the notifications.
//   - ctrl: the controller to watch.
//   - cfg: holds the notifications.enabled setting, read before each notification.
//   - log: receives the failures to show a notification.
//
// Returns:
//   - error: a failure wrapping [sessionbus.ErrUnreachable] when the session has no bus, or the
//     subscription failure.
func Run(ctx context.Context, ctrl Subscriber, cfg SettingReader, log *zerolog.Logger) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("notifications: %w", err)
	}

	defer func() { _ = conn.Close() }()

	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("notifications: %w", err)
	}

	newWatcher(newDesktop(conn), cfg, log).watch(ctx, states)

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
