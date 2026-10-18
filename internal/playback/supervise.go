// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"

	"github.com/rs/zerolog"
)

// Runner runs until ctx is canceled, as [Controller.Run] does.
type Runner interface {
	// Run runs until ctx is canceled.
	Run(ctx context.Context) error
}

// The controller is what [Supervise] runs.
var _ Runner = (*Controller)(nil)

// Supervise runs ctrl until ctx is canceled, and logs why it stopped if it failed.
//
// Parameters:
//   - ctx: cancellation for the controller.
//   - ctrl: the controller, such as a [Controller].
//   - log: the logger for the failure.
func Supervise(ctx context.Context, ctrl Runner, log *zerolog.Logger) {
	err := ctrl.Run(ctx)
	if err != nil {
		log.Error().Err(err).Msg("controller stopped")
	}
}
