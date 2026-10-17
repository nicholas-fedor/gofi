// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// playlistWrites keeps gofi's own playlists for the IPC server, through the same library the TUI
// lists them from, and tells the TUI of every change a command makes, such as gofi playlist add,
// so the Playlists view and its detail list them again. The reads pass through as they are.
type playlistWrites struct {
	// Library keeps the playlists and answers the reads.
	*playlists.Library

	// send hands playlistsChangedMsg to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
}

// The running gofi's commands change the playlists through the TUI's library.
var _ ipc.PlaylistKeeper = playlistWrites{Library: nil, send: nil}

// Add adds items to the end of a playlist and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - items: the items.
//
// Returns:
//   - playlists.Added: what the add did.
//   - error: the library's refusal or failure.
func (w playlistWrites) Add(ctx context.Context, name string, items []playback.Item) (playlists.Added, error) {
	added, err := w.Library.Add(ctx, name, items)

	return added, w.told(err)
}

// Create creates an empty playlist and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the new playlist.
//   - error: the library's refusal or failure.
func (w playlistWrites) Create(ctx context.Context, name string) (playlists.Playlist, error) {
	playlist, err := w.Library.Create(ctx, name)

	return playlist, w.told(err)
}

// Delete deletes a playlist with its entries and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//
// Returns:
//   - playlists.Playlist: the deleted playlist.
//   - error: the library's refusal or failure.
func (w playlistWrites) Delete(ctx context.Context, name string) (playlists.Playlist, error) {
	playlist, err := w.Library.Delete(ctx, name)

	return playlist, w.told(err)
}

// Move moves an entry and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: the library's refusal or failure.
func (w playlistWrites) Move(ctx context.Context, name string, from, to int) (playlists.Playlist, error) {
	playlist, err := w.Library.Move(ctx, name, from, to)

	return playlist, w.told(err)
}

// Remove removes the entries at positions and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - playlists.Playlist: the playlist after the change.
//   - error: the library's refusal or failure.
func (w playlistWrites) Remove(ctx context.Context, name string, positions []int) (playlists.Playlist, error) {
	playlist, err := w.Library.Remove(ctx, name, positions)

	return playlist, w.told(err)
}

// Rename renames a playlist and tells the TUI.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - playlists.Playlist: the renamed playlist.
//   - error: the library's refusal or failure.
func (w playlistWrites) Rename(ctx context.Context, name, newName string) (playlists.Playlist, error) {
	playlist, err := w.Library.Rename(ctx, name, newName)

	return playlist, w.told(err)
}

// told tells the TUI of a change that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the library returned it.
func (w playlistWrites) told(err error) error {
	if err == nil {
		w.send(playlistsChangedMsg{})
	}

	return err
}
