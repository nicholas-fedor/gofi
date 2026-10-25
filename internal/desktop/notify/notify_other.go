// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package notify

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Run returns at once, because desktop notifications are a Linux desktop service.
//
// Parameters:
//   - _: the context, unused.
//   - _: the snapshots, unused.
//
// Returns:
//   - error: always nil.
func (n *Notifier) Run(context.Context, <-chan playback.State) error {
	return nil
}

// Probe reports that this system has no desktop notifications.
//
// Parameters:
//   - _: the context, unused.
//
// Returns:
//   - string: always "".
//   - error: always [ErrUnsupported].
func Probe(context.Context) (string, error) {
	return "", ErrUnsupported
}
