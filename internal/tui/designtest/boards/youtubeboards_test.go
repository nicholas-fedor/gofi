// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// boardYouTubeKey is the key of the YouTube boards' YouTube source.
const boardYouTubeKey = accounts.YouTubeKey

// youtubeBoardLister returns the YouTube source's playlists the boards list: the account's 14
// playlists, each holding Liked Music's 412 videos.
//
// Returns:
//   - *playlists.PlaylistLister: the playlists.
func youtubeBoardLister() *playlists.PlaylistLister {
	return &playlists.PlaylistLister{Listing: playlists.YouTubePlaylistRows(), Tracks: playlists.LikedTracks()}
}
