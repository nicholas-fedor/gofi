// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Frame is what the TUI hands each view's draw beside the view's own state: what plays, which rows
// are favorites, and the zones of the controls the TUI acts on.
type Frame struct {
	// Playback is the latest playback snapshot.
	Playback *playback.State
	// Marks tells which rows are favorites.
	Marks Marks
	// Control returns the zone of a player control, named by its key, such as the repeat key. A
	// click on it does what the key does.
	Control func(key string) any
}

// Marks tells which of the rows a view shows are favorites, as far as the TUI has asked.
type Marks interface {
	// Album reports whether an album is a favorite.
	Album(album *media.Album) bool
	// Artist reports whether an artist is a favorite.
	Artist(artist *media.Artist) bool
	// Track reports whether a track is a favorite.
	Track(track *media.Track) bool
	// Queued reports whether a queue entry's item is a favorite.
	Queued(item *playback.Item) bool
}
