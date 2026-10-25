// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tty

import (
	"context"
	"errors"
)

// Attacher runs the TUI on the terminals that attach to gofi serve.
//
//nolint:iface // Attacher is a shared contract. The socket server consumes it and the TUI host implements it.
type Attacher interface {
	// Attach runs the TUI on term until it closes or ctx is canceled. It returns
	// [ErrReplaced] when another terminal attached in its place.
	Attach(ctx context.Context, term *Terminal) error
}

// ErrReplaced is returned when another terminal took the TUI over.
var ErrReplaced = errors.New("gofi opened in another terminal")
