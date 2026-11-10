// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// viaAPI reports whether a playlist's videos come through the Data API. They do for a playlist
// the last listing read through it. For a Google account, they also do for its liked playlists
// before any listing. A source that also reads browser cookies reads the playlists the listing
// added through them with yt-dlp. Those are Watch later and History, and Liked Music when the
// API did not list it.
//
// Parameters:
//   - playlist: the playlist ID.
//
// Returns:
//   - bool: whether the Data API reads it.
func (s *Source) viaAPI(playlist string) bool {
	switch {
	case s.session == nil:
		return false
	case s.library.byAPI(playlist):
		return true
	case playlist == links.LikedMusic || playlist == links.LikedVideos:
		return s.login.Cookies == nil || !s.library.byCookies(playlist)
	default:
		return false
	}
}

// withCookieLists adds to a Google account's listing the playlists only browser cookies reach.
// Liked Music, when the API did not list it, goes ahead of Liked Videos. Watch later and History
// follow the liked playlists, and the playlists the user made come last. None of them costs a
// run of yt-dlp until it is opened, so the listing stays as fast as the API's.
//
// Parameters:
//   - found: the playlists the Data API listed, the liked ones first.
//
// Returns:
//   - []catalog.Playlist: the listing, in a new slice.
func (s *Source) withCookieLists(found []catalog.Playlist) []catalog.Playlist {
	owner, _ := s.library.channelName()

	liked := 0
	for liked < len(found) && (found[liked].Ref == links.LikedMusic || found[liked].Ref == links.LikedVideos) {
		liked++
	}

	head := slices.Clone(found[:liked])
	if !slices.ContainsFunc(head, func(one catalog.Playlist) bool { return one.Ref == links.LikedMusic }) {
		head = slices.Insert(head, 0, s.accountPlaylist(links.LikedMusic, owner))
	}

	feeds := []catalog.Playlist{s.accountPlaylist(links.WatchLater, owner), s.accountPlaylist(links.History, owner)}

	return slices.Concat(head, feeds, found[liked:])
}

// byCookies reports whether the last listing named a playlist it did not read through the Data
// API, whose videos browser cookies then read.
//
// Parameters:
//   - ref: the playlist ID.
//
// Returns:
//   - bool: whether the listing named it outside the API.
func (l *library) byCookies(ref string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	listed := slices.ContainsFunc(l.listed, func(one catalog.Playlist) bool { return one.Ref == ref })

	return listed && !l.api[ref]
}
