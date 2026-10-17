// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// playlistKeeper changes the playlists: the running gofi, or the database of a session the
// command holds.
type playlistKeeper interface {
	// CreatePlaylist creates an empty playlist.
	CreatePlaylist(ctx context.Context, name string) (playlists.Playlist, error)
	// RenamePlaylist renames a playlist.
	RenamePlaylist(ctx context.Context, name, newName string) (playlists.Playlist, error)
	// DeletePlaylist deletes a playlist with its entries.
	DeletePlaylist(ctx context.Context, name string) (playlists.Playlist, error)
	// AddToPlaylist adds the current item, or every queued item, to the end of a playlist.
	AddToPlaylist(ctx context.Context, name string, pick playlists.Pick) (playlists.Added, error)
	// RemoveFromPlaylist removes the entries at positions, from 0.
	RemoveFromPlaylist(ctx context.Context, name string, positions []int) (playlists.Playlist, error)
	// MoveInPlaylist moves an entry from one position to another, from 0.
	MoveInPlaylist(ctx context.Context, name string, from, to int) (playlists.Playlist, error)
}

// sessionPlaylists keeps the playlists of a session, without a running gofi.
type sessionPlaylists struct {
	// lib keeps the session's playlists.
	lib *playlists.Library
	// db is the session's database, whose saved queue an add takes from.
	db *store.Store
}

// unknown stands for a length that is not known.
const unknown = "-"

var (
	// The running gofi keeps the playlists.
	_ playlistKeeper = (*ipc.Client)(nil)
	// A session keeps the playlists.
	_ playlistKeeper = sessionPlaylists{lib: nil, db: nil}
)

// AddToPlaylist adds the saved queue's current item, or every item it holds, to a playlist of
// the session.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - name: the playlist's name.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - playlists.Added: the playlist after the add, and how many items were added and left out.
//   - error: a playlists error, or the read or write failure.
func (s sessionPlaylists) AddToPlaylist(
	ctx context.Context, name string, pick playlists.Pick,
) (playlists.Added, error) {
	saved, err := resume.Load(ctx, s.db)
	if err != nil {
		return playlists.Added{}, fmt.Errorf("read the saved queue: %w", err)
	}

	items, err := playlists.Take(&saved, pick)
	if err != nil {
		return playlists.Added{}, fmt.Errorf("add to playlist: %w", err)
	}

	return s.lib.Add(ctx, name, items) //nolint:wrapcheck // playlists errors already say what failed.
}

// CreatePlaylist creates a playlist in the session.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist created.
//   - error: a playlists error, or the write failure.
func (s sessionPlaylists) CreatePlaylist(ctx context.Context, name string) (playlists.Playlist, error) {
	return s.lib.Create(ctx, name) //nolint:wrapcheck // playlists errors already say what failed.
}

// DeletePlaylist deletes a playlist of the session.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the playlist as it was.
//   - error: a playlists error, or the write failure.
func (s sessionPlaylists) DeletePlaylist(ctx context.Context, name string) (playlists.Playlist, error) {
	return s.lib.Delete(ctx, name) //nolint:wrapcheck // playlists errors already say what failed.
}

// MoveInPlaylist moves an entry of a playlist of the session.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: a playlists error, or the write failure.
func (s sessionPlaylists) MoveInPlaylist(ctx context.Context, name string, from, to int) (playlists.Playlist, error) {
	return s.lib.Move(ctx, name, from, to) //nolint:wrapcheck // playlists errors already say what failed.
}

// RemoveFromPlaylist removes entries from a playlist of the session.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: a playlists error, or the write failure.
func (s sessionPlaylists) RemoveFromPlaylist(
	ctx context.Context, name string, positions []int,
) (playlists.Playlist, error) {
	return s.lib.Remove(ctx, name, positions) //nolint:wrapcheck // playlists errors already say what failed.
}

// RenamePlaylist renames a playlist of the session.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - playlists.Playlist: the playlist renamed.
//   - error: a playlists error, or the write failure.
func (s sessionPlaylists) RenamePlaylist(ctx context.Context, name, newName string) (playlists.Playlist, error) {
	return s.lib.Rename(ctx, name, newName) //nolint:wrapcheck // playlists errors already say what failed.
}

// withKeeper runs fn with the playlists of a data directory: the running gofi's while one runs,
// or a session's of the command's own otherwise.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withKeeper(ctx context.Context, dataDir string, fn func(ctx context.Context, keeper playlistKeeper) error) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error {
			return fn(ctx, sessionPlaylists{lib: playlists.NewLibrary(sess.Store), db: sess.Store})
		},
	)
}

// tracks counts a playlist's entries in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 track or 12 tracks.
func tracks(n int) string {
	return format.Count(n, "track", "tracks")
}

// lengthText shows a length as the lists show it.
//
// Parameters:
//   - length: the length.
//
// Returns:
//   - string: the length as [format.Clock] shows it, or - when it is unknown.
func lengthText(length time.Duration) string {
	if length <= 0 {
		return unknown
	}

	return format.Clock(length)
}
