// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Playlist is one playlist on the server, as getPlaylists and getPlaylist describe it.
type Playlist struct {
	// ID identifies the playlist on the server.
	ID string `json:"id"`
	// Name is the playlist name.
	Name string `json:"name"`
	// Owner is the user name of the playlist's owner, or "" when the server does not say.
	Owner string `json:"owner"`
	// CoverArt is the cover art ID of the playlist, or "" when the server sends none. The
	// getCoverArt method takes it. Navidrome sends pl-, the playlist ID and a hash of the cover.
	CoverArt string `json:"coverArt"`
	// Created is when the playlist was created in ISO 8601, or "".
	//
	// It stays text so that a server's odd date cannot fail the whole response.
	Created string `json:"created"`
	// Changed is when the playlist last changed in ISO 8601, or "".
	//
	// It stays text, as Created does.
	Changed string `json:"changed"`
	// SongCount is how many songs the playlist holds, or 0 when the server does not say.
	SongCount int `json:"songCount"`
	// Duration is the playlist's length in seconds, or 0 when the server does not say.
	Duration int `json:"duration"`
	// Readonly reports whether the server refuses the signed-in user's changes to the playlist,
	// as an OpenSubsonic server says. A server that does not say leaves it false.
	Readonly bool `json:"readonly"`
}

// PlaylistChange is what an updatePlaylist call changes in a playlist.
type PlaylistChange struct {
	// Name is the playlist's new name, or "" to keep its name.
	Name string
	// Add are the IDs of the songs to add to the end of the playlist, in order.
	Add []string
	// Remove are the positions of the entries to remove, from 0, counted before any is removed.
	// The server removes them before it adds the songs of Add.
	Remove []int
}

// playlistList is the getPlaylists result.
type playlistList struct {
	// Playlist lists every playlist the user may play.
	Playlist []Playlist `json:"playlist"`
}

// playlistWithSongs is the getPlaylist result, which holds the playlist's own fields beside its
// songs.
type playlistWithSongs struct {
	// Playlist holds the playlist's own fields, or nil when the server sent none.
	*Playlist

	// Entry lists the playlist's songs in playlist order.
	Entry []Song `json:"entry"`
}

// Added returns when the playlist was created.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say or sent a date that
//     is not RFC 3339.
func (p *Playlist) Added() time.Time {
	return parseDate(p.Created)
}

// Length returns the playlist's length.
//
// Returns:
//   - [time.Duration]: the length, or 0 when unknown, negative or too long for a duration.
func (p *Playlist) Length() time.Duration {
	length, ok := audio.FrameTime(int64(p.Duration), 1)
	if !ok {
		return 0
	}

	return length
}

// Updated returns when the playlist last changed.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the server did not say or sent a date that
//     is not RFC 3339.
func (p *Playlist) Updated() time.Time {
	return parseDate(p.Changed)
}

// Playlists returns every playlist the user may play through one getPlaylists call: the user's
// own and the public ones of other users. They come in the server's order. The call takes no
// paging. The whole list arrives at once.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Playlist: the playlists, or nil when the user has none.
//   - error: an error for an answer without the list, or the call failure.
func (c *Client) Playlists(ctx context.Context) ([]Playlist, error) {
	resp, err := c.call(ctx, "getPlaylists", nil)
	if err != nil {
		return nil, err
	}

	if resp.Playlists == nil {
		return nil, fmt.Errorf("getPlaylists: %w", errBadResponse)
	}

	return resp.Playlists.Playlist, nil
}

// Playlist returns a playlist and its songs in playlist order through getPlaylist.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the playlist ID.
//
// Returns:
//   - Playlist: the playlist.
//   - []Song: the playlist's songs.
//   - error: [ErrNotFound] for a playlist the server does not have, an error for an answer
//     without the playlist, or the call failure.
func (c *Client) Playlist(ctx context.Context, id string) (Playlist, []Song, error) {
	resp, err := c.call(ctx, "getPlaylist", url.Values{"id": {id}})
	if err != nil {
		return Playlist{}, nil, err
	}

	if resp.Playlist == nil || resp.Playlist.Playlist == nil {
		return Playlist{}, nil, fmt.Errorf("getPlaylist: %w", errBadResponse)
	}

	return *resp.Playlist.Playlist, resp.Playlist.Entry, nil
}

// CreatePlaylist creates a playlist of songs through createPlaylist.
//
// See https://opensubsonic.netlify.app/docs/endpoints/createplaylist/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - via: where the request puts its parameters.
//   - name: the playlist's name.
//   - songs: the IDs of the playlist's songs, in order, or none.
//
// Returns:
//   - Playlist: the playlist, or the zero Playlist when the server's answer leaves it out, as a
//     server that speaks an API older than 1.14.0 does.
//   - error: the call failure.
func (c *Client) CreatePlaylist(ctx context.Context, via Encoding, name string, songs []string) (Playlist, error) {
	resp, err := c.write(ctx, via, "createPlaylist", url.Values{"name": {name}, "songId": songs})
	if err != nil {
		return Playlist{}, err
	}

	if resp.Playlist == nil || resp.Playlist.Playlist == nil {
		return Playlist{}, nil
	}

	return *resp.Playlist.Playlist, nil
}

// UpdatePlaylist changes a playlist's name and entries through one updatePlaylist call. Only the
// playlist's owner may change it.
//
// See https://opensubsonic.netlify.app/docs/endpoints/updateplaylist/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - via: where the request puts its parameters.
//   - id: the playlist ID.
//   - change: the new name, the songs to add and the entries to remove.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change,
//     [ErrNotFound] for a playlist the server does not have, or the call failure.
func (c *Client) UpdatePlaylist(ctx context.Context, via Encoding, id string, change *PlaylistChange) error {
	params := url.Values{"playlistId": {id}, "songIdToAdd": change.Add}

	if change.Name != "" {
		params.Set("name", change.Name)
	}

	for _, at := range change.Remove {
		params.Add("songIndexToRemove", strconv.Itoa(at))
	}

	_, err := c.write(ctx, via, "updatePlaylist", params)

	return err
}

// DeletePlaylist deletes a playlist through deletePlaylist.
//
// See https://opensubsonic.netlify.app/docs/endpoints/deleteplaylist/ for the call.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the playlist ID.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not delete,
//     [ErrNotFound] for a playlist the server does not have, or the call failure.
func (c *Client) DeletePlaylist(ctx context.Context, id string) error {
	_, err := c.call(ctx, "deletePlaylist", url.Values{"id": {id}})

	return err
}
