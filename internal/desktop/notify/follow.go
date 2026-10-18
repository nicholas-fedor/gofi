// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
)

// integration names the notifications in the log.
const integration = "notifications"

// Follow shows a desktop notification for each new track until ctx is canceled, as [Run] does,
// and logs why it stopped if it failed. A session without a bus is logged at Info, because gofi
// runs on without the notifications.
//
// Parameters:
//   - ctx: cancellation for the notifications.
//   - ctrl: the controller to watch.
//   - cfg: holds the notifications.enabled setting, read before each notification.
//   - log: receives the failures.
func Follow(ctx context.Context, ctrl Subscriber, cfg SettingReader, log *zerolog.Logger) {
	sessionbus.LogStopped(log, integration, Run(ctx, ctrl, cfg, log))
}
