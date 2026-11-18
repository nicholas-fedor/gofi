// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Playing is what the players show beside the playback state: the marks and pictures the TUI
// keeps, and how the current item's source is named.
type Playing struct {
	// State is the playback state to show.
	State *playback.State
	// Icons are the pictures of the mode icons, or nil to keep the glyphs.
	Icons *artwork.ModeIcons
	// Cover is the current track's cover, or nil while the placeholder shows.
	Cover *artwork.Tile
	// Source names the current item's source, with its status mark.
	Source SourceName
	// Mark follows the current item's title, such as the favorite mark, or is "".
	Mark string
	// Cursor is the entry under the mini player's up next cursor.
	Cursor int
}

// SourceName is how the Now playing panel names the current item's source: its name, and its
// status mark in the status color.
type SourceName struct {
	// Name is the source's name, such as Navidrome.
	Name string
	// Mark is the status mark, such as a filled dot for a connected source.
	Mark string
	// Tone colors the mark.
	Tone theme.Token
}
