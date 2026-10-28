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
