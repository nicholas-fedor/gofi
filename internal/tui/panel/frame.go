// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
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

// Relist is why the active source's listing starts over.
type Relist int

// ListingMsg tells every view that the active source's listing starts over in a new generation,
// and why, so a view that lists the active source while its tab is hidden lists it again.
type ListingMsg struct {
	// Why is why the listing starts over.
	Why Relist
}

// TabKeyMsg tells every view that a tab opened by its key, or that the TUI moves to another
// place. A view that shows a detail closes it, so its tab's key goes back to its listing.
type TabKeyMsg struct{}

// Covers holds the album covers the TUI has loaded for the terminal's graphics.
type Covers interface {
	// Cover returns the cover of an album at a size on a background, or nil while it has not
	// loaded and the placeholder shows.
	Cover(source, album string, size artwork.TileSize, bg color.Color) *artwork.Tile
}

// Why the active source's listing starts over.
const (
	// Switched is another source becoming active, as a pick, a step through the sources or the
	// removal of the active source makes it. What a view kept of the source before it, such as an
	// artist filter or an album's detail, means nothing to the new one.
	Switched Relist = iota + 1
	// Refreshed is the active source dropping what its browser keeps, so its listings are asked
	// for again from the top.
	Refreshed
	// Rescanned is a scan listing the local files again, which keeps the cursor on its album.
	Rescanned
	// Unfiltered is the artist filter dropped, as leaving an artist's albums drops it.
	Unfiltered
)
