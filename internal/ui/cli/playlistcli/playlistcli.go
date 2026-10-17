// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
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

var (
	// The running gofi keeps the playlists.
	_ playlistKeeper = (*ipc.Client)(nil)
	// A session keeps the playlists.
	_ playlistKeeper = sessionPlaylists{lib: nil, db: nil}
)

// Create creates an empty playlist.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrExists], or the connect or write failure.
func Create(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		playlist, err := keeper.CreatePlaylist(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return write(out, "Created %s.\n", playlist.Name)
	})
}

// Rename renames a playlist.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoPlaylist], or the connect or write
//     failure.
func Rename(ctx context.Context, out io.Writer, dataDir, name, newName string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		playlist, err := keeper.RenamePlaylist(ctx, name, newName)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return write(out, "Renamed %s to %s.\n", playlists.Clean(name), playlist.Name)
	})
}

// Add adds the playing item, or every queued item, to the end of a playlist. While gofi runs,
// they are the running gofi's. Otherwise they are the saved queue's, which gofi resumes.
//
// Parameters:
//   - ctx: bounds connecting, the reads and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNothingPlaying] or
//     [playlists.ErrNotKept], or the connect, read or write failure.
func Add(ctx context.Context, out io.Writer, dataDir, name string, pick playlists.Pick) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		added, err := keeper.AddToPlaylist(ctx, name, pick)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		left := ""
		if added.Skipped > 0 {
			left = ", leaving out " + count(added.Skipped, "radio station", "radio stations")
		}

		return write(out, "Added %s to %s%s. It holds %s.\n", tracks(added.Added), added.Playlist.Name, left,
			tracks(added.Playlist.Count))
	})
}

// Remove removes entries from a playlist by their positions. A position named twice removes one
// entry.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 1 as playlist show numbers them.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoEntry], or the connect or write failure.
func Remove(ctx context.Context, out io.Writer, dataDir, name string, positions []int) error {
	// A position named twice removes one entry, and the report counts it once.
	positions = slices.Compact(slices.Sorted(slices.Values(positions)))

	fromZero := make([]int, 0, len(positions))
	for _, pos := range positions {
		fromZero = append(fromZero, pos-1)
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		playlist, err := keeper.RemoveFromPlaylist(ctx, name, fromZero)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return write(out, "Removed %s from %s. It holds %s.\n", count(len(positions), "entry", "entries"),
			playlist.Name, tracks(playlist.Count))
	})
}

// Move moves an entry of a playlist to another position.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the playlist's name.
//   - from: the entry's position, from 1 as playlist show numbers them.
//   - to: its new position, from 1.
//
// Returns:
//   - error: a playlists error such as [playlists.ErrNoEntry], or the connect or write failure.
func Move(ctx context.Context, out io.Writer, dataDir, name string, from, to int) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper playlistKeeper) error {
		playlist, err := keeper.MoveInPlaylist(ctx, name, from-1, to-1)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the playlists errors say what failed.
		}

		return write(out, "Moved entry %d of %s to %d.\n", from, playlist.Name, to)
	})
}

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
	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error {
			return fn(ctx, sessionPlaylists{lib: playlists.NewLibrary(sess.Store), db: sess.Store})
		},
	)
}

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
