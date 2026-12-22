// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"
	"errors"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// fallback shows each notification through the desktop, or in the terminal when the desktop has
// nothing to show it. A notification never shows in both.
type fallback struct {
	// desktop asks the desktop first.
	desktop sender
	// terminal hands a notification to the terminals gofi runs in, without waiting.
	terminal func(summary, body string)
	// log receives why the terminal shows the notifications.
	log *zerolog.Logger
	// logged reports whether that was logged since the desktop last showed one.
	logged bool
}

var _ sender = (*fallback)(nil)

// send shows a notification.
//
// The desktop is asked each time, so it shows the notifications again once its service answers.
//
// Parameters:
//   - ctx: bounds the send.
//   - summary: the title line.
//   - body: the body, plain text.
//
// Returns:
//   - error: the failure of a desktop whose service answers.
func (f *fallback) send(ctx context.Context, summary, body string) error {
	err := f.desktop.send(ctx, summary, body)
	if !errors.Is(err, ErrNoService) && !errors.Is(err, followers.ErrUnavailable) {
		f.logged = false

		return err
	}

	if !f.logged {
		f.logged = true

		f.log.Info().Err(err).Msg("the terminal shows the notifications")
	}

	f.terminal(summary, body)

	return nil
}
