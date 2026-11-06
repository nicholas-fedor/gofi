// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
)

// Frame is what the TUI hands each view's draw beside the view's own state: what plays, which rows
// are favorites, the zones of the controls the TUI acts on, and the album covers.
type Frame struct {
	// Playback is the latest playback snapshot.
	Playback *playback.State
	// Marks tells which rows are favorites.
	Marks Marks
	// Control returns the zone of a player control, named by its key, such as the repeat key. A
	// click on it does what the key does.
	Control func(key string) any
	// Covers holds the album covers drawn so far.
	Covers Covers
}

// PlaybackMsg hands every view each new playback snapshot as it arrives, whether its tab shows
// or not, so a view can follow what changes between snapshots.
type PlaybackMsg struct {
	// State is the snapshot.
	State *playback.State
}

// ChangedMsg tells every view that one of gofi's own libraries changed, through the TUI or through
// a command outside it, so a view that lists the library lists it again.
type ChangedMsg struct {
	// Kind is the library that changed: [changes.KindFavorites], [changes.KindHistory],
	// [changes.KindPlaylists] or [changes.KindStations].
	Kind changes.Kind
}

// Covers holds the album covers the TUI has loaded for the terminal's graphics.
type Covers interface {
	// Cover returns the cover of an album at a size on a background, or nil while it has not
	// loaded and the placeholder shows.
	Cover(source, album string, size artwork.TileSize, bg color.Color) *artwork.Tile
}
