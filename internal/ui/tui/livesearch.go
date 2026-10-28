// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// localSearchMsg reports whether a search of every source asks the music folders, as the
// search.local setting holds it after a change of the settings, such as through gofi config set,
// which the running gofi writes itself.
type localSearchMsg struct {
	// on is the search.local value.
	on bool
}

// readLocalSearch reads whether a search of every source asks the music folders.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: the search.local value.
//   - error: the read failure, or a value that is not a boolean.
func readLocalSearch(ctx context.Context, cfg settingReader) (bool, error) {
	value, err := cfg.Get(ctx, settings.SearchLocalKey)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", settings.SearchLocalKey, err)
	}

	on, err := strconv.ParseBool(value.Text)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", settings.SearchLocalKey, err)
	}

	return on, nil
}

// applyLocalSearch puts the music folders in search or leaves them out of it in listed, as the
// search.local setting says. A setting that cannot be read leaves them as listed, and the reason
// goes to log.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - listed: the sources, which change in place.
//   - cfg: the settings.
//   - log: the logger for a setting that cannot be read.
func applyLocalSearch(ctx context.Context, listed []source.Connection, cfg settingReader, log *zerolog.Logger) {
	on, err := readLocalSearch(ctx, cfg)
	if err != nil {
		log.Warn().Err(err).Msg("the music folders stay in search")

		return
	}

	for i := range listed {
		if listed[i].Key == source.LocalKey {
			listed[i].InSearch = on
		}
	}
}

// followLocalSearch puts the music folders in search or leaves them out as search.local says
// after a change of the settings. The search asks the new members from its next query, as after
// the Sources view's i, and the Local card shows the change. A lineup that has the music folders
// that way already, as after i or gofi source search local, which also deliver the change, stays
// as it is.
//
// Parameters:
//   - msg: whether a search of every source asks the music folders.
func (m *Model) followLocalSearch(msg *localSearchMsg) {
	src, ok := m.lineup.byKey(source.LocalKey)
	if !ok || src.InSearch == msg.on {
		return
	}

	m.lineup.markInSearch(source.LocalKey, msg.on)
}
