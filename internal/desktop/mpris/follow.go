// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
)

// integration names the media controls in the log.
const integration = "media controls"

// Follow puts gofi in the desktop's media controls until ctx is canceled, as [Run] does, and
// logs why it stopped if it failed. A session without a bus is logged at Info, because gofi runs
// on without the media controls.
//
// Parameters:
//   - ctx: cancellation for the media controls.
//   - ctrl: the controller to watch and drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - app: raises and quits gofi serve, or nil for a gofi that runs its own TUI.
//   - log: receives the failures.
func Follow(ctx context.Context, ctrl Controller, art ArtFinder, app App, log *zerolog.Logger) {
	sessionbus.LogStopped(log, integration, Run(ctx, ctrl, art, app, log))
}
