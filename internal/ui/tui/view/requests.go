// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import "github.com/nicholas-fedor/gofi/internal/media"

// OpenArtistMsg asks the TUI to open an artist's albums on the artist's own source, as enter on
// an artist found by a search or kept as a favorite does. The view that asks keeps its own state,
// so the TUI can show it again.
type OpenArtistMsg struct {
	// Artist is the artist, whose Source and Ref list their albums.
	Artist media.Artist
}

// ActivateSourceMsg asks the TUI to make another source the active one, which every tab that
// lists a source then lists, as a pick in a source menu or the source keys do.
type ActivateSourceMsg struct {
	// Key is the source to make active, or "" to step through the sources by Step.
	Key string
	// Step is how many places to step through the sources that list a catalog, such as 1 for
	// the next one or -1 for the one before, when Key is "".
	Step int
}
