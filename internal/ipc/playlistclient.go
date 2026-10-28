// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// AddToPlaylist adds the instance's current item, or every item it queued, to the end of a
// playlist.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - playlists.Added: the playlist after the add, and how many items were added and left out.
//   - error: the call failure, a [CodeInvalidParams] error for nothing playing, an empty queue,
//     only radio stations, or a name nothing has.
func (c *Client) AddToPlaylist(ctx context.Context, name string, pick playback.Pick) (playlists.Added, error) {
	var result playlistAddedResult

	err := c.call(ctx, methodPlaylistAdd, playlistAddParams{Name: name, Pick: pick.String()}, &result)
	if err != nil {
		return playlists.Added{}, err
	}

	return playlists.Added{Playlist: playlistOf(&result.Playlist), Added: result.Added, Skipped: result.Skipped}, nil
}

// CreatePlaylist creates an empty playlist in the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist's name, count and length.
//   - error: the call failure, a [CodeInvalidParams] error for a name taken or one no playlist
//     may take.
func (c *Client) CreatePlaylist(ctx context.Context, name string) (playlists.Playlist, error) {
	return c.playlistCall(ctx, methodPlaylistCreate, playlistNameParams{Name: name})
}

// DeletePlaylist deletes a playlist of the instance, with its entries.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist as it was.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing has.
func (c *Client) DeletePlaylist(ctx context.Context, name string) (playlists.Playlist, error) {
	return c.playlistCall(ctx, methodPlaylistDelete, playlistNameParams{Name: name})
}

// MoveInPlaylist moves an entry of a playlist of the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: the call failure, a [CodeInvalidParams] error for a position outside the playlist
//     or a name nothing has.
func (c *Client) MoveInPlaylist(ctx context.Context, name string, from, to int) (playlists.Playlist, error) {
	return c.playlistCall(ctx, methodPlaylistMove, playlistMoveParams{Name: name, From: from, To: to})
}

// PlayPlaylist replaces the instance's queue with the entries of a playlist that can play, in
// order, and plays them.
//
// Parameters:
//   - ctx: bounds the call, which waits for the first entry to open.
//   - name: the playlist's name.
//
// Returns:
//   - string: the playlist's name.
//   - int: how many entries were queued.
//   - int: how many entries were left out, as they cannot play.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing has or a playlist
//     with nothing that can play.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) PlayPlaylist(ctx context.Context, name string) (shown string, played, skipped int, err error) {
	return c.sendPlay(ctx, playlistPlayParams{Name: name, Shuffle: false})
}

// RemoveFromPlaylist removes entries from a playlist of the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: the call failure, a [CodeInvalidParams] error for a position outside the playlist
//     or a name nothing has.
func (c *Client) RemoveFromPlaylist(ctx context.Context, name string, positions []int) (playlists.Playlist, error) {
	return c.playlistCall(ctx, methodPlaylistRemove, playlistRemoveParams{Name: name, Positions: positions})
}

// RenamePlaylist renames a playlist of the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - playlists.Playlist: the playlist's new name, count and length.
//   - error: the call failure, a [CodeInvalidParams] error for a name nothing has or one taken.
func (c *Client) RenamePlaylist(ctx context.Context, name, newName string) (playlists.Playlist, error) {
	return c.playlistCall(ctx, methodPlaylistRename, playlistRenameParams{Name: name, NewName: newName})
}

// ShufflePlaylist replaces the instance's queue with the entries of a playlist that can play,
// turns shuffle on, and plays them from a random entry.
//
// Parameters:
//   - ctx: bounds the call, which waits for the first entry to open.
//   - name: the playlist's name.
//
// Returns:
//   - string: the playlist's name.
//   - int: how many entries were queued.
//   - int: how many entries were left out, as they cannot play.
//   - error: as [Client.PlayPlaylist] returns.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) ShufflePlaylist(ctx context.Context, name string) (shown string, played, skipped int, err error) {
	return c.sendPlay(ctx, playlistPlayParams{Name: name, Shuffle: true})
}

// sendPlay sends a playlist play.
//
// Parameters:
//   - ctx: bounds the call.
//   - params: the playlist, and whether to shuffle it.
//
// Returns:
//   - string: the playlist's name.
//   - int: how many entries were queued.
//   - int: how many entries were left out.
//   - error: the call failure.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c *Client) sendPlay(
	ctx context.Context, params playlistPlayParams,
) (shown string, played, skipped int, err error) {
	var result playlistPlayedResult

	err = c.call(ctx, methodPlaylistPlay, params, &result)
	if err != nil {
		return "", 0, 0, err
	}

	return result.Name, result.Played, result.Skipped, nil
}

// playlistCall sends a call whose result is a playlist.
//
// Parameters:
//   - ctx: bounds the call.
//   - method: the method.
//   - params: its params.
//
// Returns:
//   - playlists.Playlist: the playlist's name, count and length.
//   - error: the call failure.
func (c *Client) playlistCall(ctx context.Context, method string, params any) (playlists.Playlist, error) {
	var result playlistResult

	err := c.call(ctx, method, params, &result)
	if err != nil {
		return playlists.Playlist{}, err
	}

	return playlistOf(&result), nil
}

// playlistOf turns a playlist's wire form into a playlist.
//
// Parameters:
//   - result: the wire form.
//
// Returns:
//   - playlists.Playlist: the playlist, with its name, count and length.
func playlistOf(result *playlistResult) playlists.Playlist {
	return playlists.Playlist{
		Created: time.Time{}, Updated: time.Time{}, Name: result.Name, ID: 0, Count: result.Count,
		Duration: time.Duration(result.DurationMs) * time.Millisecond,
	}
}
