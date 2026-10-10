// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package notify

import (
	"context"

	"github.com/rs/zerolog"
)

// Run returns at once, because desktop notifications are a Linux desktop service.
//
// Parameters:
//   - _: the context, unused.
//   - _: the controller, unused.
//   - _: the settings, unused.
//   - _: the logger, unused.
//
// Returns:
//   - error: always nil.
func Run(context.Context, Subscriber, SettingReader, *zerolog.Logger) error {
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
