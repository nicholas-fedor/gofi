// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sessionbus

import (
	"errors"

	"github.com/rs/zerolog"
)

// LogStopped logs why a desktop integration stopped, if it failed. A session without a bus is
// logged at Info, because gofi runs on without the integration.
//
// Parameters:
//   - log: the logger.
//   - integration: names the integration, such as media controls.
//   - err: what the integration's Run returned.
func LogStopped(log *zerolog.Logger, integration string, err error) {
	if err == nil {
		return
	}

	if errors.Is(err, ErrUnreachable) {
		log.Info().Err(err).Str("integration", integration).Msg("desktop integration is off")

		return
	}

	log.Warn().Err(err).Str("integration", integration).Msg("desktop integration stopped")
}
