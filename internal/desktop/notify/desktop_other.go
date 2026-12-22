// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package notify

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// desktop is the sender of a system without the notification service, where the terminal shows
// every notification.
type desktop struct{}

var _ sender = (*desktop)(nil)

// newDesktop returns the sender.
//
// Parameters:
//   - _: the unused bus connection.
//
// Returns:
//   - *desktop: the sender.
func newDesktop(func(ctx context.Context) (*dbus.Conn, error)) *desktop {
	return &desktop{}
}

// Probe reports that only Linux has the notification service.
//
// Parameters:
//   - _: the unused context.
//
// Returns:
//   - string: always "".
//   - error: always [ErrUnsupported].
func Probe(context.Context) (string, error) {
	return "", ErrUnsupported
}

// send shows nothing.
//
// Parameters:
//   - _: the unused context.
//   - _: the unused title line.
//   - _: the unused body.
//
// Returns:
//   - error: always [ErrNoService].
func (*desktop) send(context.Context, string, string) error {
	return ErrNoService
}
