// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
)

// DesktopProbe checks the session bus and its notification service, and names the service.
// [notify.Probe] is the production implementation.
type DesktopProbe func(ctx context.Context) (string, error)

// desktopTimeout bounds the desktop check.
const desktopTimeout = 5 * time.Second

// CheckDesktop reports whether the session bus and the notification service answer. The media
// controls use the bus. Without them gofi still plays, so their absence is a warning.
//
// Parameters:
//   - ctx: bounds the check.
//   - probe: checks the bus and the service.
//
// Returns:
//   - Check: the result.
func CheckDesktop(ctx context.Context, probe DesktopProbe) Check {
	ctx, cancel := context.WithTimeout(ctx, desktopTimeout)
	defer cancel()

	check := Check{Err: nil, Name: "desktop", Detail: "", Warn: ""}

	server, err := probe(ctx)

	switch {
	case err == nil:
		check.Detail = "session bus, notifications by " + server
	case errors.Is(err, notify.ErrUnsupported):
		check.Detail = "not used on this system"
	case errors.Is(err, notify.ErrNoService):
		check.Warn = "session bus, but no notification service"
	default:
		check.Warn = "no session bus, so no media controls or notifications"
	}

	return check
}
