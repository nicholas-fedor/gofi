// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Service changes gofi's own playlists as the commands ask: the local [Library] of a command that
// runs without gofi, or [Remote] through the running gofi. It has no mock, since a mock of it would
// import this package back. The tests use the library itself.
//
//mockery:generate: false
type Service interface {
	// Create creates an empty playlist.
	Create(ctx context.Context, name string) (Playlist, error)
	// Rename renames a playlist.
	Rename(ctx context.Context, name, newName string) (Playlist, error)
	// Delete deletes a playlist with its entries, by its ID and the count its question showed.
	Delete(ctx context.Context, id int64, count int) (Playlist, error)
	// AddPicked adds the queue's current item, or every item it holds, to the end of a playlist.
	AddPicked(ctx context.Context, name string, pick queue.Pick) (Added, error)
	// Remove removes the entries at positions, from 0.
	Remove(ctx context.Context, name string, positions []int) (Playlist, error)
	// Move moves an entry from one position to another, from 0.
	Move(ctx context.Context, name string, from, to int) (Playlist, error)
}

// Checker tells which playlist entries can still play, as [availability.Checker] does.
type Checker interface {
	// Check returns whether each item can still play, in the order of items.
	//
	// Parameters:
	//   - ctx: bounds the check.
	//   - items: the entries' items.
	//
	// Returns:
	//   - []availability.Availability: one per item.
	//   - error: the check failure.
	Check(ctx context.Context, items []queue.Item) ([]availability.Availability, error)
}

// The library's own check reads what the database records and the local files.
var _ Checker = (*availability.Checker)(nil)

// The library changes the playlists of its own database.
var _ Service = (*Library)(nil)

// AddPicked adds the current item of the queue the library reads, or every item it holds in play
// order. It adds them to the end of the playlist named name, as [Library.Add] adds items.
//
// Parameters:
//   - ctx: bounds the read of the queue and the write.
//   - name: the playlist's name, in any case.
//   - pick: which of the queue's items to add.
//
// Returns:
//   - Added: the playlist after the add, and how many items were added and left out.
//   - error: [queue.ErrNothingPlaying], [queue.ErrQueueEmpty], [queue.ErrBadPick], the
//     errors [Library.Add] returns, or the failure to read the queue.
func (l *Library) AddPicked(ctx context.Context, name string, pick queue.Pick) (Added, error) {
	saved, err := l.saved(ctx)
	if err != nil {
		return Added{}, err
	}

	items, err := saved.Take(pick)
	if err != nil {
		return Added{}, err //nolint:wrapcheck // The refusals of a pick say what the caller got wrong.
	}

	return l.Add(ctx, name, items)
}

// UseQueue names the queue [Library.AddPicked] takes its items from: the running gofi's, or the
// saved queue a command reads without it. It is set before the library is used, and a library
// given none adds from an empty queue.
//
// Parameters:
//   - saved: reads the queue.
func (l *Library) UseQueue(saved func(ctx context.Context) (queue.Saved, error)) {
	l.saved = saved
}

// noQueue reads an empty queue, for a library that was given none.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - queue.Saved: a queue with no items and no current entry.
//   - error: always nil.
func noQueue(context.Context) (queue.Saved, error) {
	return queue.Saved{
		Items: nil, Order: nil, Current: -1, Position: 0, Volume: 0, Repeat: queue.RepeatOff, Shuffle: false,
	}, nil
}
