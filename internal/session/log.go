// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"github.com/rs/zerolog"
)

// LogStart logs where the session keeps gofi's data, and the database files whose group or
// other permissions opening it took away.
//
// Parameters:
//   - log: the logger.
func (s *Session) LogStart(log *zerolog.Logger) {
	log.Info().Str("data", s.Dirs.Data).Msg("starting")

	if tightened := s.Store.Tightened(); len(tightened) > 0 {
		log.Info().Strs("files", tightened).Msg("made the database files readable by the owner only")
	}
}
