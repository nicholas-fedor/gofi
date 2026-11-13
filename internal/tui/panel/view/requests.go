// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// OpenArtistMsg asks the TUI to open an artist's albums on the artist's own source, as enter on
// an artist found by a search or kept as a favorite does. The view that asks keeps its own state,
// so the TUI can show it again.
type OpenArtistMsg struct {
	// Artist is the artist, whose Source and Ref list their albums.
	Artist catalog.Artist
}

// OpenAlbumMsg asks the TUI to open an album's detail on the album's own source, which becomes the
// active one, as enter on a favorite album does. The Albums tab opens with every album of the
// source under the detail.
type OpenAlbumMsg struct {
	// Album is the album, whose Source and Ref load its tracks.
	Album catalog.Album
}

// CloseArtistMsg asks the TUI to leave the artist whose albums the Albums view lists, as esc does
// there: the view lists every album again, or the search the artist was found by shows again.
type CloseArtistMsg struct{}

// ActivateSourceMsg asks the TUI to make another source the active one, which every tab that
// lists a source then lists, as a pick in a source menu or the source keys do.
type ActivateSourceMsg struct {
	// Key is the source to make active, or "" to step through the sources by Step.
	Key string
	// Step is how many places to step through the sources that list a catalog, such as 1 for
	// the next one or -1 for the one before, when Key is "".
	Step int
}

// LibrarySettingsMsg asks the TUI to open the Settings view on its Library section, where the
// music folders live, as the local files' Edit button does.
type LibrarySettingsMsg struct{}

// RefreshMsg asks the TUI to refresh the active source and list it again, as ctrl+r does, such as
// after the source was signed in to again.
type RefreshMsg struct{}
