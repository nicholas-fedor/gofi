// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// keysPerRequest is the most rating keys one request that adds to a playlist names in its URI. A
// track's key takes a few digits, and 100 of them take about 1 KB of the URL.
const keysPerRequest = 100

// Playlist returns a playlist's own metadata, such as whether it is smart, through one request.
//
// See https://developer.plex.tv/pms/#tag/Playlist/operation/playlistGetPlaylist for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//
// Returns:
//   - Metadata: the playlist.
//   - error: an error for a key that is not a rating key, [ErrNotFound] for a playlist the server
//     does not have, or the call failure.
func (s *MediaServer) Playlist(ctx context.Context, ratingKey string) (Metadata, error) {
	err := checkKey(ratingKey)
	if err != nil {
		return Metadata{}, err
	}

	var result listResponse

	target := s.base.JoinPath("playlists", url.PathEscape(ratingKey))

	err = GetJSON(ctx, s.http, s.id, http.MethodGet, target, s.token, &result)
	if err != nil {
		return Metadata{}, err
	}

	items := result.MediaContainer.items()
	if len(items) == 0 {
		return Metadata{}, fmt.Errorf("playlist %s: %w", ratingKey, ErrNotFound)
	}

	return items[0], nil
}

// CreatePlaylist creates an audio playlist of tracks, through one request that names them by a
// library URI. A playlist of no tracks starts blank.
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistPostSlash for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - machine: the server's machine identifier, which the URI names.
//   - title: the playlist's name.
//   - ratingKeys: the tracks' rating keys, in order, or none.
//
// Returns:
//   - Metadata: the playlist.
//   - error: an error for a key that is not a rating key, or the call failure.
func (s *MediaServer) CreatePlaylist(
	ctx context.Context, machine, title string, ratingKeys []string,
) (Metadata, error) {
	params := url.Values{"type": {"audio"}, "title": {title}, "smart": {"0"}}

	if len(ratingKeys) > 0 {
		uri, err := libraryURI(machine, ratingKeys)
		if err != nil {
			return Metadata{}, err
		}

		params.Set("uri", uri)
	}

	target := s.base.JoinPath("playlists")

	target.RawQuery = params.Encode()

	var result listResponse

	err := GetJSON(ctx, s.http, s.id, http.MethodPost, target, s.token, &result)
	if err != nil {
		return Metadata{}, err
	}

	items := result.MediaContainer.items()
	if len(items) == 0 {
		return Metadata{}, fmt.Errorf("create playlist: %w", ErrBadResponse)
	}

	return items[0], nil
}

// RenamePlaylist gives a playlist a new name, as an edit of its title field.
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistPutPlaylist for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//   - title: the new name.
//
// Returns:
//   - error: an error for a key that is not a rating key, [ErrNotFound], or the call failure.
func (s *MediaServer) RenamePlaylist(ctx context.Context, ratingKey, title string) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	target := s.base.JoinPath("playlists", url.PathEscape(ratingKey))

	target.RawQuery = url.Values{"title.value": {title}, "title.locked": {"1"}}.Encode()

	return s.send(ctx, http.MethodPut, target)
}

// DeletePlaylist deletes a playlist.
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistDeletePlaylist for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//
// Returns:
//   - error: an error for a key that is not a rating key, [ErrNotFound], or the call failure.
func (s *MediaServer) DeletePlaylist(ctx context.Context, ratingKey string) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	return s.send(ctx, http.MethodDelete, s.base.JoinPath("playlists", url.PathEscape(ratingKey)))
}

// AddToPlaylist adds tracks to the end of a playlist, in order. It names 100 tracks a request.
// On a smart playlist the call replaces the playlist's rules instead. Callers add only to a
// playlist that is not smart.
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistPutItems for the
// call.
//
// Parameters:
//   - ctx: bounds the calls.
//   - machine: the server's machine identifier, which the URI names.
//   - ratingKey: the playlist's rating key.
//   - ratingKeys: the tracks' rating keys.
//
// Returns:
//   - error: an error for a key that is not a rating key, [ErrNotFound], or the call failure. The
//     requests sent before a failure have added their tracks.
func (s *MediaServer) AddToPlaylist(ctx context.Context, machine, ratingKey string, ratingKeys []string) error {
	err := checkKey(ratingKey)
	if err != nil {
		return err
	}

	for chunk := range slices.Chunk(ratingKeys, keysPerRequest) {
		uri, err := libraryURI(machine, chunk)
		if err != nil {
			return err
		}

		target := s.base.JoinPath("playlists", url.PathEscape(ratingKey), "items")

		target.RawQuery = url.Values{"uri": {uri}}.Encode()

		err = s.send(ctx, http.MethodPut, target)
		if err != nil {
			return err
		}
	}

	return nil
}

// RemoveFromPlaylist removes one entry from a playlist that is not smart.
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistDeleteItemsGenerator
// for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//   - entry: the entry's [Metadata.PlaylistItemID].
//
// Returns:
//   - error: an error for a key that is not a rating key, [ErrNotFound], or the call failure.
func (s *MediaServer) RemoveFromPlaylist(ctx context.Context, ratingKey, entry string) error {
	err := checkKeys(ratingKey, entry)
	if err != nil {
		return err
	}

	target := s.base.JoinPath("playlists", url.PathEscape(ratingKey), "items", url.PathEscape(entry))

	return s.send(ctx, http.MethodDelete, target)
}

// MovePlaylistEntry moves an entry of a playlist that is not smart to follow another, or to the
// start when after is "".
//
// See https://developer.plex.tv/pms/#tag/Library-Playlists/operation/playlistPutItemsMove for
// the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - ratingKey: the playlist's rating key.
//   - entry: the entry's [Metadata.PlaylistItemID].
//   - after: the [Metadata.PlaylistItemID] of the entry it is to follow, or "".
//
// Returns:
//   - error: an error for a key that is not a rating key, [ErrNotFound], or the call failure.
func (s *MediaServer) MovePlaylistEntry(ctx context.Context, ratingKey, entry, after string) error {
	err := checkKeys(ratingKey, entry)
	if err != nil {
		return err
	}

	target := s.base.JoinPath("playlists", url.PathEscape(ratingKey), "items", url.PathEscape(entry), "move")

	if after != "" {
		err = checkKey(after)
		if err != nil {
			return err
		}

		target.RawQuery = url.Values{"after": {after}}.Encode()
	}

	return s.send(ctx, http.MethodPut, target)
}

// send sends one request whose answer has nothing to read.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - target: the URL.
//
// Returns:
//   - error: the call failure.
func (s *MediaServer) send(ctx context.Context, method string, target *url.URL) error {
	resp, err := do(ctx, s.http, s.id, method, target, s.token)
	if err != nil {
		return err
	}

	_ = resp.Body.Close()

	return nil
}

// libraryURI returns the URI that names tracks of a server's library, as a playlist call takes
// them.
//
// Parameters:
//   - machine: the server's machine identifier.
//   - ratingKeys: the tracks' rating keys.
//
// Returns:
//   - string: the URI, such as server://abc/com.plexapp.plugins.library/library/metadata/1,2.
//   - error: an error for a key that is not a rating key.
func libraryURI(machine string, ratingKeys []string) (string, error) {
	err := checkKeys(ratingKeys...)
	if err != nil {
		return "", err
	}

	return "server://" + machine + "/" + libraryIdentifier + "/library/metadata/" + strings.Join(ratingKeys, ","), nil
}

// checkKeys refuses any key that is not a rating key, which is one or more digits.
//
// Parameters:
//   - keys: the keys.
//
// Returns:
//   - error: the first refusal, or nil.
func checkKeys(keys ...string) error {
	for _, key := range keys {
		err := checkKey(key)
		if err != nil {
			return err
		}
	}

	return nil
}
