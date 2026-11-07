// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Remote changes and plays the playlists of the running gofi over its socket. A call's failure is
// the running gofi's or the connection's. The running gofi's is an [*ipc.Error], which is
// [ipc.CodeInvalidParams] for the caller's mistake.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// Played is what playing a playlist queued.
type Played struct {
	// Name is the playlist's name.
	Name string
	// Played is how many entries were queued.
	Played int
	// Skipped is how many entries were left out, as they cannot play.
	Skipped int
}

// The running gofi changes its playlists as the library does.
var _ Service = Remote{Client: nil}

// AddPicked adds the running gofi's current item, or every item it queued, to the end of a
// playlist.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - Added: the playlist after the add, and how many items were added and left out.
//   - error: the call failure.
func (r Remote) AddPicked(ctx context.Context, name string, pick queue.Pick) (Added, error) {
	result, err := ipc.Call(ctx, r.Client, addMethod, addParams{Name: name, Pick: pick.String()})
	if err != nil {
		return Added{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return Added{Playlist: playlistOf(&result.Playlist), Added: result.Added, Skipped: result.Skipped}, nil
}

// Create creates an empty playlist in the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//
// Returns:
//   - Playlist: the playlist's name, count and length.
//   - error: the call failure.
func (r Remote) Create(ctx context.Context, name string) (Playlist, error) {
	return answered(ipc.Call(ctx, r.Client, createMethod, nameParams{Name: name}))
}

// Delete deletes a playlist of the running gofi, with its entries, as [Library.Delete] does.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the playlist's ID.
//   - count: how many entries the question showed it holding.
//
// Returns:
//   - Playlist: the playlist as it was.
//   - error: the call failure.
func (r Remote) Delete(ctx context.Context, id int64, count int) (Playlist, error) {
	return answered(ipc.Call(ctx, r.Client, deleteMethod, deleteParams{ID: id, Count: count}))
}

// Move moves an entry of a playlist of the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - from: the entry's position, from 0.
//   - to: its new position, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: the call failure.
func (r Remote) Move(ctx context.Context, name string, from, to int) (Playlist, error) {
	return answered(ipc.Call(ctx, r.Client, moveMethod, moveParams{Name: name, From: from, To: to}))
}

// Play replaces the running gofi's queue with the entries of a playlist that can play. It plays
// them in order, or shuffled from a random entry with shuffle turned on.
//
// Parameters:
//   - ctx: bounds the call, which waits for the first entry to open.
//   - name: the playlist's name.
//   - shuffle: whether to shuffle the playlist.
//
// Returns:
//   - Played: the playlist's name, and how many entries were queued and left out.
//   - error: the call failure.
func (r Remote) Play(ctx context.Context, name string, shuffle bool) (Played, error) {
	result, err := ipc.Call(ctx, r.Client, playMethod, playParams{Name: name, Shuffle: shuffle})
	if err != nil {
		return Played{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return Played(result), nil
}

// Remove removes entries from a playlist of the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - positions: the entries' positions, from 0.
//
// Returns:
//   - Playlist: the playlist after the change.
//   - error: the call failure.
func (r Remote) Remove(ctx context.Context, name string, positions []int) (Playlist, error) {
	return answered(ipc.Call(ctx, r.Client, removeMethod, removeParams{Name: name, Positions: positions}))
}

// Rename renames a playlist of the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the playlist's name.
//   - newName: its new name.
//
// Returns:
//   - Playlist: the playlist's new name, count and length.
//   - error: the call failure.
func (r Remote) Rename(ctx context.Context, name, newName string) (Playlist, error) {
	return answered(ipc.Call(ctx, r.Client, renameMethod, renameParams{Name: name, NewName: newName}))
}

// answered turns the answer of a call whose result is a playlist into the playlist.
//
// Parameters:
//   - result: the wire form.
//   - err: the call failure.
//
// Returns:
//   - Playlist: the playlist, with its name, count and length.
//   - error: err.
func answered(result playlistResult, err error) (Playlist, error) {
	if err != nil {
		return Playlist{}, err
	}

	return playlistOf(&result), nil
}

// playlistOf turns a playlist's wire form into a playlist.
//
// Parameters:
//   - result: the wire form.
//
// Returns:
//   - Playlist: the playlist, with its name, count and length.
func playlistOf(result *playlistResult) Playlist {
	return Playlist{
		Created: time.Time{}, Updated: time.Time{}, Name: result.Name, ID: 0, Count: result.Count,
		Duration: time.Duration(result.DurationMs) * time.Millisecond,
	}
}
