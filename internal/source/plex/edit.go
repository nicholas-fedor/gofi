// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// errSmartAdd is returned for an add to a smart playlist, since Plex would replace the playlist's
// rules with what is added.
var errSmartAdd = errors.New("plex would replace the smart playlist's rules with the tracks")

// The server changes its account's playlists.
var _ source.PlaylistEditor = (*server)(nil)

// CreatePlaylist creates an audio playlist of tracks for the account.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - name: the playlist's name.
//   - tracks: the tracks' rating keys, in order, or none.
//
// Returns:
//   - catalog.Playlist: the playlist.
//   - error: the call failure.
func (s *server) CreatePlaylist(ctx context.Context, name string, tracks []string) (catalog.Playlist, error) {
	list, err := withRefresh(ctx, s, func(server *pms.MediaServer) (pms.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.CreatePlaylist(callCtx, s.machine(), name, tracks)
	})
	if err != nil {
		return catalog.Playlist{}, fmt.Errorf("create playlist: %w", refused(err))
	}

	return s.playlist(&list), nil
}

// RenamePlaylist gives a playlist a new name.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's rating key.
//   - name: the new name.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a refused change, or the call failure.
func (s *server) RenamePlaylist(ctx context.Context, playlist, name string) error {
	return s.change(ctx, "rename playlist", func(ctx context.Context, server *pms.MediaServer) error {
		return server.RenamePlaylist(ctx, playlist, name)
	})
}

// DeletePlaylist deletes a playlist.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's rating key.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a refused delete, or the call failure.
func (s *server) DeletePlaylist(ctx context.Context, playlist string) error {
	return s.change(ctx, "delete playlist", func(ctx context.Context, server *pms.MediaServer) error {
		return server.DeletePlaylist(ctx, playlist)
	})
}

// AddToPlaylist adds tracks to the end of a playlist, in order. It reads the playlist first and
// refuses a smart one.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - playlist: the playlist's rating key.
//   - tracks: the tracks' rating keys.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a smart playlist or a refused change,
//     or the call failure.
func (s *server) AddToPlaylist(ctx context.Context, playlist string, tracks []string) error {
	return s.change(ctx, "add to playlist", func(ctx context.Context, server *pms.MediaServer) error {
		list, err := server.Playlist(ctx, playlist)
		if err != nil {
			return err
		}

		if list.Smart {
			return fmt.Errorf("%w: %w", source.ErrNotAllowed, errSmartAdd)
		}

		return server.AddToPlaylist(ctx, s.machine(), playlist, tracks)
	})
}

// RemoveFromPlaylist removes entries from a playlist, found among its entries as the server lists
// them now. It sends a request for each entry.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - playlist: the playlist's rating key.
//   - entries: the entries to remove.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, an error matching
//     [source.ErrNotAllowed] for a refused change, or the call failure. The requests sent before
//     a failure have removed their entries.
func (s *server) RemoveFromPlaylist(ctx context.Context, playlist string, entries []catalog.PlaylistEntry) error {
	items, err := s.allEntries(ctx, playlist)
	if err != nil {
		return fmt.Errorf("remove from playlist: %w", err)
	}

	ids := make([]string, 0, len(entries))

	for _, entry := range entries {
		at, ok := catalog.FindEntry(items, ratingKey, entry)
		if !ok {
			return fmt.Errorf("remove from playlist: %w", source.ErrNoEntry)
		}

		ids = append(ids, string(items[at].PlaylistItemID))
	}

	return s.change(ctx, "remove from playlist", func(ctx context.Context, server *pms.MediaServer) error {
		for _, id := range ids {
			err := server.RemoveFromPlaylist(ctx, playlist, id)
			if err != nil {
				return err
			}
		}

		return nil
	})
}

// MoveInPlaylist moves an entry of a playlist to follow another, or to the start when after is nil.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - playlist: the playlist's rating key.
//   - entry: the entry to move.
//   - after: the entry it is to follow, or nil to move it first.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, an error matching
//     [source.ErrNotAllowed] for a refused change, or the call failure.
func (s *server) MoveInPlaylist(
	ctx context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
) error {
	items, err := s.allEntries(ctx, playlist)
	if err != nil {
		return fmt.Errorf("move in playlist: %w", err)
	}

	from, ok := catalog.FindEntry(items, ratingKey, entry)
	if !ok {
		return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
	}

	target, follow := -1, ""

	if after != nil {
		target, ok = catalog.FindEntry(items, ratingKey, *after)
		if !ok {
			return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
		}

		follow = string(items[target].PlaylistItemID)
	}

	if catalog.MovedTo(from, target) == from {
		return nil
	}

	return s.change(ctx, "move in playlist", func(ctx context.Context, server *pms.MediaServer) error {
		return server.MovePlaylistEntry(ctx, playlist, string(items[from].PlaylistItemID), follow)
	})
}

// change runs calls that change the account's playlists, renewing the token once when the server
// refuses it. The calls take the API timeout.
//
// Parameters:
//   - ctx: bounds the calls.
//   - what: names the change, for its error.
//   - calls: the calls, given the server with the token in use.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a request the server refuses, or the
//     call failure.
func (s *server) change(
	ctx context.Context, what string, calls func(ctx context.Context, server *pms.MediaServer) error,
) error {
	_, err := withRefresh(ctx, s, func(server *pms.MediaServer) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, calls(callCtx, server)
	})
	if err != nil {
		return fmt.Errorf("%s: %w", what, refused(err))
	}

	return nil
}

// machine returns the server's machine identifier, which a library URI names.
//
// Returns:
//   - string: the identifier the account keeps.
func (s *server) machine() string {
	return s.acct.Extra[tv.ExtraMachine]
}

// refused makes a request the server refuses with HTTP 403 match [source.ErrNotAllowed].
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: err, matching [source.ErrNotAllowed] too when the server refused it.
func refused(err error) error {
	if errors.Is(err, pms.ErrForbidden) {
		return fmt.Errorf("%w: %w", source.ErrNotAllowed, err)
	}

	return err
}

// ratingKey returns an entry's rating key, which is the Ref of its track.
//
// Parameters:
//   - item: the entry.
//
// Returns:
//   - string: the rating key.
func ratingKey(item *pms.Metadata) string {
	return string(item.RatingKey)
}
