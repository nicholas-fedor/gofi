// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// errLaterCopy is returned for a move of a track's second or later copy in a playlist. Every copy
// shares its entry ID, and the server moves the first.
var errLaterCopy = errors.New("jellyfin moves only the first copy of a track a playlist holds more than once")

// The server changes its user's playlists.
var _ source.PlaylistEditor = (*server)(nil)

// CreatePlaylist creates a private playlist of tracks for the user.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - name: the playlist's name.
//   - tracks: the tracks' item IDs, in order, or none.
//
// Returns:
//   - catalog.Playlist: the playlist, with its name and count.
//   - error: the call failure.
func (s *server) CreatePlaylist(ctx context.Context, name string, tracks []string) (catalog.Playlist, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	id, err := s.client.CreatePlaylist(ctx, s.userID, name, tracks)
	if err != nil {
		return catalog.Playlist{}, fmt.Errorf("create playlist: %w", err)
	}

	return catalog.Playlist{
		Source: s.key, Ref: id, Title: name, Owner: "", Count: len(tracks), Duration: 0, Smart: false, ReadOnly: false,
	}, nil
}

// RenamePlaylist gives a playlist a new name.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's item ID.
//   - name: the new name.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change, or
//     the call failure.
func (s *server) RenamePlaylist(ctx context.Context, playlist, name string) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.RenamePlaylist(ctx, playlist, name)
	if err != nil {
		return fmt.Errorf("rename playlist: %w", err)
	}

	return nil
}

// DeletePlaylist deletes a playlist, as only its owner or an administrator may.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist's item ID.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not delete, or
//     the call failure.
func (s *server) DeletePlaylist(ctx context.Context, playlist string) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.DeletePlaylist(ctx, playlist)
	if err != nil {
		return fmt.Errorf("delete playlist: %w", err)
	}

	return nil
}

// AddToPlaylist adds tracks to the end of a playlist, in order.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist's item ID.
//   - tracks: the tracks' item IDs.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change, or
//     the call failure.
func (s *server) AddToPlaylist(ctx context.Context, playlist string, tracks []string) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	err := s.client.AddToPlaylist(ctx, s.userID, playlist, tracks)
	if err != nil {
		return fmt.Errorf("add to playlist: %w", err)
	}

	return nil
}

// RemoveFromPlaylist removes entries from a playlist, found among its entries as the server lists
// them now. Every copy of a track shares its entry ID. Removing one copy removes them all, as it
// does in Jellyfin's own apps.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist's item ID.
//   - entries: the entries to remove.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, an error matching
//     [source.ErrNotAllowed] for a playlist the user may not change, or the call failure.
func (s *server) RemoveFromPlaylist(ctx context.Context, playlist string, entries []catalog.PlaylistEntry) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.PlaylistEntries(ctx, s.userID, playlist)
	if err != nil {
		return fmt.Errorf("remove from playlist: %w", err)
	}

	ids := make([]string, 0, len(entries))

	for _, entry := range entries {
		at, ok := catalog.FindEntry(items, itemID, entry)
		if !ok {
			return fmt.Errorf("remove from playlist: %w", source.ErrNoEntry)
		}

		ids = append(ids, items[at].PlaylistItemID)
	}

	err = s.client.RemoveFromPlaylist(ctx, playlist, ids)
	if err != nil {
		return fmt.Errorf("remove from playlist: %w", err)
	}

	return nil
}

// MoveInPlaylist moves an entry of a playlist to follow another, or to the start when after is nil.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist's item ID.
//   - entry: the entry to move, the first copy of its track.
//   - after: the entry it is to follow, or nil to move it first.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, a refusal of a later
//     copy of a track, an error matching [source.ErrNotAllowed] for a playlist the user may not
//     change, or the call failure.
func (s *server) MoveInPlaylist(
	ctx context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
) error {
	if entry.Copy > 0 {
		return fmt.Errorf("move in playlist: %w", errLaterCopy)
	}

	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	items, err := s.client.PlaylistEntries(ctx, s.userID, playlist)
	if err != nil {
		return fmt.Errorf("move in playlist: %w", err)
	}

	from, ok := catalog.FindEntry(items, itemID, entry)
	if !ok {
		return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
	}

	target := -1

	if after != nil {
		target, ok = catalog.FindEntry(items, itemID, *after)
		if !ok {
			return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
		}
	}

	to := catalog.MovedTo(from, target)
	if to == from {
		return nil
	}

	err = s.client.MovePlaylistEntry(ctx, playlist, items[from].PlaylistItemID, to)
	if err != nil {
		return fmt.Errorf("move in playlist: %w", err)
	}

	return nil
}

// itemID returns an item's ID, which is the Ref of its track.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the ID.
func itemID(item *api.Item) string {
	return item.ID
}
