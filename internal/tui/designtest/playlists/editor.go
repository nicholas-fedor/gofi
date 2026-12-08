// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// PlaylistEditor is a source's playlist editor that records each change it is asked for and makes
// none of them, as a server's editor would be asked.
type PlaylistEditor struct {
	// Err fails every change when set.
	Err error
	// Edits records each change in order, such as "rename pl-04 Day" or "move pl-04 t7@0 after t5@0".
	Edits []string
}

// The fake changes a source's playlists.
var _ source.PlaylistEditor = (*PlaylistEditor)(nil)

// AddToPlaylist records an add of tracks.
//
// Parameters:
//   - ctx: unused.
//   - playlist: the playlist's Ref.
//   - tracks: the tracks' Refs.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) AddToPlaylist(_ context.Context, playlist string, tracks []string) error {
	return e.record("add", playlist, strings.Join(tracks, ","))
}

// CreatePlaylist records a new playlist of tracks.
//
// Parameters:
//   - ctx: unused.
//   - name: the playlist's name.
//   - tracks: the tracks' Refs.
//
// Returns:
//   - catalog.Playlist: the playlist, with its name and count, or the zero Playlist with Err.
//   - error: Err.
func (e *PlaylistEditor) CreatePlaylist(_ context.Context, name string, tracks []string) (catalog.Playlist, error) {
	err := e.record("create", name, strings.Join(tracks, ","))
	if err != nil {
		return catalog.Playlist{}, err
	}

	return catalog.Playlist{
		Source: "", Ref: "new", Title: name, Owner: "", Count: len(tracks), Duration: 0, Smart: false, ReadOnly: false,
	}, nil
}

// DeletePlaylist records a delete.
//
// Parameters:
//   - ctx: unused.
//   - playlist: the playlist's Ref.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) DeletePlaylist(_ context.Context, playlist string) error {
	return e.record("delete", playlist)
}

// MoveInPlaylist records a move, naming each entry as its track and copy, such as t7@0.
//
// Parameters:
//   - ctx: unused.
//   - playlist: the playlist's Ref.
//   - entry: the entry to move.
//   - after: the entry it is to follow, or nil.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) MoveInPlaylist(
	_ context.Context, playlist string, entry catalog.PlaylistEntry, after *catalog.PlaylistEntry,
) error {
	follows := "first"
	if after != nil {
		follows = "after " + entryName(*after)
	}

	return e.record("move", playlist, entryName(entry), follows)
}

// RemoveFromPlaylist records a removal, naming each entry as its track and copy.
//
// Parameters:
//   - ctx: unused.
//   - playlist: the playlist's Ref.
//   - entries: the entries.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) RemoveFromPlaylist(_ context.Context, playlist string, entries []catalog.PlaylistEntry) error {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entryName(entry))
	}

	return e.record("remove", playlist, strings.Join(names, ","))
}

// RenamePlaylist records a new name.
//
// Parameters:
//   - ctx: unused.
//   - playlist: the playlist's Ref.
//   - name: the new name.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) RenamePlaylist(_ context.Context, playlist, name string) error {
	return e.record("rename", playlist, name)
}

// record records a change, its words joined by spaces.
//
// Parameters:
//   - words: the change's words.
//
// Returns:
//   - error: Err.
func (e *PlaylistEditor) record(words ...string) error {
	e.Edits = append(e.Edits, strings.Join(words, " "))

	return e.Err
}

// entryName names an entry as its track's Ref and its copy, such as t7@0.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - string: the name.
func entryName(entry catalog.PlaylistEntry) string {
	return fmt.Sprintf("%s@%d", entry.Track, entry.Copy)
}
