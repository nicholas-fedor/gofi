// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
)

// Builtins lists the rows of gofi's built-in lists, as [library.Lists] does, which the details of
// Favorites and Recently played show.
type Builtins interface {
	// Favorites returns every favorite, newest first, each with whether it can still play.
	Favorites(ctx context.Context) ([]favorites.Favorite, error)
	// Recent returns every play, newest first, each with whether it can still play.
	Recent(ctx context.Context) (library.Plays, error)
}

// openDetail opens the detail of the playlist under the cursor and asks its source for the
// playlist's tracks, under the view's generation.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when the cursor is on no loaded playlist.
func (s *State) openDetail() tea.Cmd {
	playlist, ok := s.playlists.Focused()
	if !ok {
		return nil
	}

	s.detail = newDetail(&playlist, &s.deps)
	s.detail.list.Resize(s.height)

	return s.reloadDetail()
}

// reloadDetail asks the view's source for the tracks of its open playlist detail, under the
// view's generation. These are the rows of Favorites or Recently played, or the entries of one of
// gofi's own playlists, each with whether it can still play. For another source, they are its
// tracks. The detail shows its loading row until they land.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil while no detail shows.
func (s *State) reloadDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	if lists := s.builtins(&src); lists != nil && library.BuiltIn(open.album.Ref) {
		open.start(gen)

		return loadBuiltin(ctx, gen, lists, &open.album)
	}

	if own := s.own(&src); own != nil {
		open.start(gen)

		return loadEntries(ctx, gen, own, &open.album)
	}

	return open.load(ctx, gen, src.Lists.PlaylistTracks)
}

// refreshDetail asks again for the rows of the open detail of one of gofi's own lists, under the
// view's generation. It keeps the rows it shows until the answer lands, which keeps the cursor in
// range.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil while no such detail shows.
func (s *State) refreshDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	open.list.Gen = gen

	if lists := s.builtins(&src); lists != nil && library.BuiltIn(open.album.Ref) {
		return loadBuiltin(ctx, gen, lists, &open.album)
	}

	if own := s.own(&src); own != nil {
		return loadEntries(ctx, gen, own, &open.album)
	}

	return nil
}

// landDetail takes in the tracks the detail asked for. An answer for the open playlist and the
// view's generation sets the source's status. Its failure is logged, except for one of gofi's own
// playlists that a command deleted, whose detail closes. The rows of gofi's own lists get the
// names of their sources. Other answers are stale and dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landDetail(msg *tracksMsg) {
	if s.detail == nil || !s.detail.land(msg) {
		return
	}

	if errors.Is(msg.err, playlists.ErrNoPlaylist) {
		s.detail = nil

		return
	}

	s.noted(msg.key, msg.err)

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load playlist")

		return
	}

	open := s.detail

	switch {
	case open.entries != nil:
		open.origins = entryOrigins(open.entries, s.deps.SourceName)
	case open.builtin() == library.FavoritesRef:
		open.origins = favoriteOrigins(open.favorites, s.deps.SourceName)
	case open.builtin() == library.RecentRef:
		open.origins = playOrigins(&open.plays, s.deps.SourceName)
	default:
		// The other playlists' tracks all play from the playlist's source.
	}
}
