// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Keeper keeps gofi's own playlists for the commands that reach the running gofi, through the
// same library the running gofi lists them from, and calls changed after every change that went
// through, such as gofi playlist add, so what lists the playlists can list them again. The reads
// pass through as they are.
type Keeper struct {
	// Library keeps the playlists and answers the reads.
	*Library

	// changed hears of every change that went through.
	changed func()
}

// NewKeeper returns a keeper of the playlists lib keeps.
//
// Parameters:
//   - lib: the library.
//   - changed: hears of every change that went through.
//
// Returns:
//   - Keeper: the keeper.
func NewKeeper(lib *Library, changed func()) Keeper {
	return Keeper{Library: lib, changed: changed}
}

// Add adds items to the end of a playlist and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - items: the items.
//
// Returns:
//   - Added: what the add did.
//   - error: the library's refusal or failure.
func (k Keeper) Add(ctx context.Context, name string, items []playback.Item) (Added, error) {
	added, err := k.Library.Add(ctx, name, items)

	return added, k.told(err)
}

// Create creates an empty playlist and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//
// Returns:
//   - Playlist: the new playlist.
//   - error: the library's refusal or failure.
func (k Keeper) Create(ctx context.Context, name string) (Playlist, error) {
	playlist, err := k.Library.Create(ctx, name)

	return playlist, k.told(err)
}

// Delete deletes a playlist with its entries and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//
// Returns:
//   - Playlist: the deleted playlist.
//   - error: the library's refusal or failure.
func (k Keeper) Delete(ctx context.Context, name string) (Playlist, error) {
	playlist, err := k.Library.Delete(ctx, name)

	return playlist, k.told(err)
}

// Move moves an entry and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: the library's refusal or failure.
func (k Keeper) Move(ctx context.Context, name string, from, to int) (Playlist, error) {
	playlist, err := k.Library.Move(ctx, name, from, to)

	return playlist, k.told(err)
}

// Remove removes the entries at positions and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: the library's refusal or failure.
func (k Keeper) Remove(ctx context.Context, name string, positions []int) (Playlist, error) {
	playlist, err := k.Library.Remove(ctx, name, positions)

	return playlist, k.told(err)
}

// Rename renames a playlist and tells of the change.
//
// Parameters:
//   - ctx: bounds the change.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - Playlist: the renamed playlist.
//   - error: the library's refusal or failure.
func (k Keeper) Rename(ctx context.Context, name, newName string) (Playlist, error) {
	playlist, err := k.Library.Rename(ctx, name, newName)

	return playlist, k.told(err)
}

// told tells of a change that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the library returned it.
func (k Keeper) told(err error) error {
	if err == nil {
		k.changed()
	}

	return err
}
