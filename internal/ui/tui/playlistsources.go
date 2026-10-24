// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "github.com/nicholas-fedor/gofi/internal/sources/roster"

// playlistSources returns the sources the Playlists view lists, in the order of its source menu:
// gofi's own playlists first, then the sources that list albums as well, which are the servers,
// by name, and then the sources that keep playlists alone, which are the YouTube and SoundCloud
// accounts, by name. The local files keep no playlists and are left out.
//
// Returns:
//   - []roster.Source: the sources, in a new slice.
func (s *sourceSet) playlistSources() []roster.Source {
	listed := make([]roster.Source, 0, len(s.list)+1)
	if s.own != nil {
		listed = append(listed, *s.own)
	}

	for _, alone := range []bool{false, true} {
		for i := range s.list {
			if s.list[i].Lists != nil && s.list[i].PlaylistsOnly == alone {
				listed = append(listed, s.list[i])
			}
		}
	}

	return listed
}

// ownTotal returns the count a source's own listing gives it, which its card in the Sources view
// shows: how many albums it lists, or how many playlists for a source that keeps playlists
// alone, such as YouTube.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *sourceSet) ownTotal(src *roster.Source) (int, bool) {
	if src.PlaylistsOnly {
		return s.playlistTotal(src.Key)
	}

	return s.total(src.Key)
}

// noted sets the status of a source from the outcome of a call made for it outside the set's
// generations, as the set's current generation reports it. The outcome of a canceled
// call says nothing about the source and is dropped, and so is one for gofi's own playlists,
// which are always there.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *sourceSet) noted(key string, err error) {
	s.report(s.gen, key, err)
}

// refreshKey drops what the browser of the source with key keeps, when it keeps anything, so its
// listings are asked for again.
//
// Parameters:
//   - key: the key of the source.
func (s *sourceSet) refreshKey(key string) {
	src, ok := s.byKey(key)
	if !ok {
		return
	}

	if cached, ok := src.Browser.(interface{ Refresh() }); ok {
		cached.Refresh()
	}
}
