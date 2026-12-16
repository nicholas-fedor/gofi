// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// newPlaylist is the body of a request that creates a playlist.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type newPlaylist struct {
	// Name is the playlist's name.
	Name string `json:"Name"`
	// UserID is the playlist's owner.
	UserID string `json:"UserId"`
	// MediaType is the kind of the playlist's items, Audio.
	MediaType string `json:"MediaType"`
	// IDs are the item IDs of the playlist's entries, in order.
	IDs []string `json:"Ids"`
	// Public reports whether every user may see the playlist.
	Public bool `json:"IsPublic"`
}

// createdPlaylist is the answer to a request that creates a playlist.
//
//nolint:tagliatelle // The Jellyfin wire format uses PascalCase.
type createdPlaylist struct {
	// ID is the playlist's item ID.
	ID string `json:"Id"`
}

// idsPerRequest is the most IDs one request that adds to or removes from a playlist puts in its
// query. The server's default request line takes 8 KB, and 100 IDs of 32 characters with their
// commas take about 3.3 KB.
const idsPerRequest = 100

// CreatePlaylist creates a private playlist of audio items for the user.
//
// See https://api.jellyfin.org/#tag/Playlists/operation/CreatePlaylist for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - userID: the playlist's owner.
//   - name: the playlist's name.
//   - ids: the item IDs of its entries, in order, or none.
//
// Returns:
//   - string: the playlist's item ID.
//   - error: the call failure.
func (c *Client) CreatePlaylist(ctx context.Context, userID, name string, ids []string) (string, error) {
	body := newPlaylist{Name: name, IDs: slices.Clone(ids), UserID: userID, MediaType: typeAudio, Public: false}

	var created createdPlaylist

	err := c.change(ctx, http.MethodPost, "/Playlists", nil, body, &created)
	if err != nil {
		return "", err
	}

	return created.ID, nil
}

// RenamePlaylist gives a playlist a new name.
//
// See https://api.jellyfin.org/#tag/Playlists/operation/UpdatePlaylist for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - playlistID: the playlist's item ID.
//   - name: the new name.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change,
//     [ErrNotFound], or the call failure.
func (c *Client) RenamePlaylist(ctx context.Context, playlistID, name string) error {
	return c.change(ctx, http.MethodPost, playlistPath(playlistID), nil, map[string]string{"Name": name}, nil)
}

// DeletePlaylist deletes a playlist, as only its owner or an administrator may. The server
// answers HTTP 401 for anyone else.
//
// See https://api.jellyfin.org/#tag/Library/operation/DeleteItem for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - playlistID: the playlist's item ID.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not delete,
//     [ErrNotFound], or the call failure.
func (c *Client) DeletePlaylist(ctx context.Context, playlistID string) error {
	path := "/Items/" + url.PathEscape(playlistID)

	resp, err := c.exchange(ctx, http.MethodDelete, path, nil, nil, http.Header{headerAccept: {jsonType}})
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%s: %w", path, source.ErrNotAllowed)
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return nil
}

// AddToPlaylist adds items to the end of a playlist, in order. It sends 100 IDs a request.
//
// See https://api.jellyfin.org/#tag/Playlists/operation/AddItemToPlaylist for the call.
//
// Parameters:
//   - ctx: bounds the calls.
//   - userID: the user adding them.
//   - playlistID: the playlist's item ID.
//   - ids: the item IDs.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change,
//     [ErrNotFound], or the call failure. The requests sent before a failure have added their
//     items.
func (c *Client) AddToPlaylist(ctx context.Context, userID, playlistID string, ids []string) error {
	for chunk := range slices.Chunk(ids, idsPerRequest) {
		query := url.Values{"ids": {strings.Join(chunk, ",")}, paramUser: {userID}}

		err := c.change(ctx, http.MethodPost, playlistPath(playlistID)+"/Items", query, nil, nil)
		if err != nil {
			return err
		}
	}

	return nil
}

// RemoveFromPlaylist removes entries from a playlist. It sends 100 entry IDs a request. Every
// entry of one item shares its entry ID. The server removes every copy of an item that is in a
// playlist more than once.
//
// See https://api.jellyfin.org/#tag/Playlists/operation/RemoveItemFromPlaylist for the call.
//
// Parameters:
//   - ctx: bounds the calls.
//   - playlistID: the playlist's item ID.
//   - entryIDs: the entries' [Item.PlaylistItemID].
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change,
//     [ErrNotFound], or the call failure. The requests sent before a failure have removed their
//     entries.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID string, entryIDs []string) error {
	for chunk := range slices.Chunk(entryIDs, idsPerRequest) {
		query := url.Values{"entryIds": {strings.Join(chunk, ",")}}

		err := c.change(ctx, http.MethodDelete, playlistPath(playlistID)+"/Items", query, nil, nil)
		if err != nil {
			return err
		}
	}

	return nil
}

// MovePlaylistEntry moves a playlist's entry to a new position. The server moves the first entry
// with the entry ID.
//
// See https://api.jellyfin.org/#tag/Playlists/operation/MoveItem for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - playlistID: the playlist's item ID.
//   - entryID: the entry's [Item.PlaylistItemID].
//   - to: where the entry ends up, from 0, among the entries the user may see.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change,
//     [ErrNotFound], or the call failure.
func (c *Client) MovePlaylistEntry(ctx context.Context, playlistID, entryID string, to int) error {
	path := playlistPath(playlistID) + "/Items/" + url.PathEscape(entryID) + "/Move/" + strconv.Itoa(to)

	return c.change(ctx, http.MethodPost, path, nil, nil, nil)
}
