// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
)

// NewDeps returns what the Radio view lists from and changes.
//
// The caller hands each of favs, dir, noter and adder in as a nil interface when it has none,
// since the view tells a missing one by its nil.
//
// Parameters:
//   - stations: the stations the user keeps.
//   - favs: marks the favorite stations, or nil while gofi keeps no favorites.
//   - dir: radio-browser.info, which Browse finds stations in, or nil to offer no Browse.
//   - noter: remembers the stations played from Browse, or nil.
//   - adder: adds the stations Browse finds, or nil.
//   - decoder: tells what decodes a stream of a codec, such as gofi itself or ffmpeg.
//
// Returns:
//   - *Deps: the dependencies.
func NewDeps(
	stations StationLister, favs StationFavorites, dir browse.Directory, noter browse.Noter, adder browse.Adder,
	decoder func(codec string) ffmpeg.Support,
) *Deps {
	return &Deps{
		Stations: stations, Favorites: favs, Decoder: decoder, Directory: dir, Noter: noter, Adder: adder,
	}
}
