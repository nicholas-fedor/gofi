// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// formPost names the OpenSubsonic extension that lets a server take a call's parameters as a form
// in a POST body.
const formPost = "formPost"

// The server changes its user's playlists.
var _ source.PlaylistEditor = (*server)(nil)

// CreatePlaylist creates a playlist of tracks through one createPlaylist call.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - name: the playlist's name.
//   - tracks: the song IDs, in order, or none.
//
// Returns:
//   - catalog.Playlist: the playlist, or one with only its name and source when the server's
//     answer leaves the playlist out, as a server older than API 1.14.0 does.
//   - error: the call failure.
func (s *server) CreatePlaylist(ctx context.Context, name string, tracks []string) (catalog.Playlist, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	via, err := s.encoding(ctx)
	if err != nil {
		return catalog.Playlist{}, err
	}

	list, err := s.client.CreatePlaylist(ctx, via, name, tracks)
	if err != nil {
		return catalog.Playlist{}, fmt.Errorf("create playlist: %w", err)
	}

	if list.ID == "" {
		list.Name = name
	}

	return s.playlist(&list), nil
}

// RenamePlaylist gives a playlist a new name through updatePlaylist.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist ID.
//   - name: the new name.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user does not own, or
//     the call failure.
func (s *server) RenamePlaylist(ctx context.Context, playlist, name string) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	change := api.PlaylistChange{Name: name, Add: nil, Remove: nil}

	err := s.client.UpdatePlaylist(ctx, api.InQuery, playlist, &change)
	if err != nil {
		return fmt.Errorf("rename playlist: %w", err)
	}

	return nil
}

// DeletePlaylist deletes a playlist through deletePlaylist.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - playlist: the playlist ID.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user does not own, or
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

// AddToPlaylist adds tracks to the end of a playlist through updatePlaylist.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist ID.
//   - tracks: the song IDs, in order.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for a playlist the user may not change, or
//     the call failure.
func (s *server) AddToPlaylist(ctx context.Context, playlist string, tracks []string) error {
	return s.update(ctx, playlist, &api.PlaylistChange{Name: "", Add: tracks, Remove: nil})
}

// RemoveFromPlaylist removes entries from a playlist through updatePlaylist, by their positions in
// the playlist as getPlaylist lists it now.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist ID.
//   - entries: the entries to remove.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, an error matching
//     [source.ErrNotAllowed] for a playlist the user may not change, or the call failure.
func (s *server) RemoveFromPlaylist(ctx context.Context, playlist string, entries []catalog.PlaylistEntry) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := s.client.Playlist(ctx, playlist)
	if err != nil {
		return fmt.Errorf("remove from playlist: %w", err)
	}

	positions := make([]int, 0, len(entries))

	for _, entry := range entries {
		at, ok := catalog.FindEntry(songs, songID, entry)
		if !ok {
			return fmt.Errorf("remove from playlist: %w", source.ErrNoEntry)
		}

		positions = append(positions, at)
	}

	return s.update(ctx, playlist, &api.PlaylistChange{Name: "", Add: nil, Remove: positions})
}

// MoveInPlaylist moves an entry of a playlist to follow another, or to the start when after is nil.
//
// The Subsonic API cannot move an entry. One updatePlaylist call removes every entry from the
// first that moves to the end of the playlist and adds them back in their new order. The server
// does both in one go. A track it leaves out of getPlaylist, such as a missing file, keeps its
// place among the entries before the ones added back, since gofi cannot name it.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist ID.
//   - entry: the entry to move.
//   - after: the entry it is to follow, or nil to move it first.
//
// Returns:
//   - error: [source.ErrNoEntry] for an entry the playlist no longer has, an error matching
//     [source.ErrNotAllowed] for a playlist the user may not change, or the call failure.
func (s *server) MoveInPlaylist(
	ctx context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	_, songs, err := s.client.Playlist(ctx, playlist)
	if err != nil {
		return fmt.Errorf("move in playlist: %w", err)
	}

	from, ok := catalog.FindEntry(songs, songID, entry)
	if !ok {
		return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
	}

	target := -1

	if after != nil {
		target, ok = catalog.FindEntry(songs, songID, *after)
		if !ok {
			return fmt.Errorf("move in playlist: %w", source.ErrNoEntry)
		}
	}

	to := catalog.MovedTo(from, target)
	if to == from {
		return nil
	}

	ids := make([]string, 0, len(songs))
	for i := range songs {
		ids = append(ids, songs[i].ID)
	}

	moved := slices.Insert(slices.Delete(slices.Clone(ids), from, from+1), to, ids[from])
	first := min(from, to)

	tail := make([]int, 0, len(ids)-first)
	for at := first; at < len(ids); at++ {
		tail = append(tail, at)
	}

	return s.update(ctx, playlist, &api.PlaylistChange{Name: "", Add: moved[first:], Remove: tail})
}

// update changes a playlist's entries through one updatePlaylist call, sent as a form where the
// server takes one, since its list of songs can be long.
//
// Parameters:
//   - ctx: bounds the calls, within the API timeout.
//   - playlist: the playlist ID.
//   - change: the songs to add and the entries to remove.
//
// Returns:
//   - error: the call failure.
func (s *server) update(ctx context.Context, playlist string, change *api.PlaylistChange) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	via, err := s.encoding(ctx)
	if err != nil {
		return err
	}

	err = s.client.UpdatePlaylist(ctx, via, playlist, change)
	if err != nil {
		return fmt.Errorf("update playlist: %w", err)
	}

	return nil
}

// encoding returns how the server takes a call that changes what it keeps, such as a playlist or
// a star: as a form where it has the OpenSubsonic formPost extension, and in the query otherwise.
//
// Parameters:
//   - ctx: bounds the call that lists the extensions, the first time.
//
// Returns:
//   - api.Encoding: how to send the call.
//   - error: the failure to list the extensions.
func (s *server) encoding(ctx context.Context) (api.Encoding, error) {
	form, err := s.extensions.has(ctx, formPost)
	if err != nil {
		return api.InQuery, fmt.Errorf("check the server's extensions: %w", err)
	}

	if form {
		return api.InForm, nil
	}

	return api.InQuery, nil
}

// songID returns a song's ID, which is the Ref of its track.
//
// Parameters:
//   - song: the song.
//
// Returns:
//   - string: the ID.
func songID(song *api.Song) string {
	return song.ID
}
