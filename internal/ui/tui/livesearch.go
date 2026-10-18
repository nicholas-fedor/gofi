// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// localSearchMsg reports whether a search of every source asks the music folders, as the
// search.local setting holds it after a change of the settings, such as through gofi config set,
// which the running gofi writes itself.
type localSearchMsg struct {
	// on is the search.local value.
	on bool
}

// searchLocalKey is the setting that keeps the music folders in search.
const searchLocalKey = "search.local"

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
	value, err := cfg.Get(ctx, searchLocalKey)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", searchLocalKey, err)
	}

	on, err := strconv.ParseBool(value.Text)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", searchLocalKey, err)
	}

	return on, nil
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
	src, ok := m.lineup.byKey(sources.LocalKey)
	if !ok || src.InSearch == msg.on {
		return
	}

	m.lineup.markInSearch(sources.LocalKey, msg.on)
}
