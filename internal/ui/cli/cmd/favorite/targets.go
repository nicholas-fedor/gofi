// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/favorite"
)

// ErrBadTarget is returned for --album or --artist with --station, and for an empty --station.
var ErrBadTarget = errors.New("--album and --artist go with --current, and --station takes a name")

// targetOf returns what the flags of favorite add or remove name.
//
// Parameters:
//   - flags: the flags.
//
// Returns:
//   - favorites.Target: the target.
//   - error: [ErrBadTarget] for --album or --artist with --station.
func targetOf(flags *favorite.TargetFlags) (favorites.Target, error) {
	if flags.Station != "" {
		if flags.Album || flags.Artist {
			return favorites.Target{}, ErrBadTarget
		}

		return favorites.Target{Station: flags.Station, Kind: favorites.KindStation}, nil
	}

	switch {
	case flags.Album:
		return favorites.Target{Station: "", Kind: favorites.KindAlbum}, nil
	case flags.Artist:
		return favorites.Target{Station: "", Kind: favorites.KindArtist}, nil
	default:
		return favorites.Target{Station: "", Kind: favorites.KindTrack}, nil
	}
}
