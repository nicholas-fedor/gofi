// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Target is what a favorite command names: the current item as a track, its album or its
// artist, or a station the user added by its name.
type Target struct {
	// Station is the name of the station, or "" for the current item.
	Station string
	// Kind is what of the current item to mark: [KindTrack], [KindAlbum] or [KindArtist]. A
	// station's target has [KindStation].
	Kind Kind
}

// Service marks and unmarks what the favorite commands name: the local [Library] of a command that
// runs without gofi, or [Remote] through the running gofi. It has no mock, since a mock of it would
// import this package back. The tests use the library itself.
//
//mockery:generate: false
type Service interface {
	// Mark marks what a target names as a favorite, and reports whether it was not one before.
	Mark(ctx context.Context, target Target) (Favorite, bool, error)
	// Unmark unmarks what a target names, and reports whether it was a favorite.
	Unmark(ctx context.Context, target Target) (Favorite, bool, error)
}

// The library marks the favorites of its own database.
var _ Service = (*Library)(nil)

// Mark marks what a target names as a favorite. That is a station by its name, or the current item
// of the queue the library reads. The current item is marked as a track, or as its album or artist.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - target: what to mark.
//
// Returns:
//   - Favorite: the favorite.
//   - bool: whether it was not a favorite before.
//   - error: [playback.ErrNothingPlaying] with no current item, the errors [Library.Current],
//     [Library.Station] and [Library.Add] return, or the failure to read the queue.
func (l *Library) Mark(ctx context.Context, target Target) (Favorite, bool, error) {
	fav, err := l.resolve(ctx, target)
	if err != nil {
		return Favorite{}, false, err
	}

	added, err := l.Add(ctx, &fav)
	if err != nil {
		return Favorite{}, false, err
	}

	return fav, added, nil
}

// Unmark unmarks what a target names, as [Library.Mark] finds it.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - target: what to unmark.
//
// Returns:
//   - Favorite: the favorite.
//   - bool: whether it was a favorite.
//   - error: the errors [Library.Mark] returns finding it, or the write failure.
func (l *Library) Unmark(ctx context.Context, target Target) (Favorite, bool, error) {
	fav, err := l.resolve(ctx, target)
	if err != nil {
		return Favorite{}, false, err
	}

	removed, err := l.Remove(ctx, fav.Key())
	if err != nil {
		return Favorite{}, false, err
	}

	return fav, removed, nil
}

// UseQueue names the queue whose current item a target names: the running gofi's, or the saved
// queue a command reads without it. It is set before the library is used. A library given none
// reads an empty queue, so only a station can be marked through it.
//
// Parameters:
//   - saved: reads the queue.
func (l *Library) UseQueue(saved func(ctx context.Context) (playback.Saved, error)) {
	l.saved = saved
}

// resolve returns the favorite a target names: a station by its name, or the current item of the
// queue the library reads. It reads the queue only for a target that names no station.
//
// Parameters:
//   - ctx: bounds the reads.
//   - target: what to find.
//
// Returns:
//   - Favorite: the favorite.
//   - error: [playback.ErrNothingPlaying] with no current item, the errors [Library.Current] and
//     [Library.Station] return, or the failure to read the queue.
func (l *Library) resolve(ctx context.Context, target Target) (Favorite, error) {
	if target.Station != "" {
		return l.Station(ctx, target.Station)
	}

	queue, err := l.saved(ctx)
	if err != nil {
		return Favorite{}, err
	}

	items, err := queue.Take(playback.PickCurrent)
	if err != nil {
		return Favorite{}, fmt.Errorf("find the current item: %w", err)
	}

	return l.Current(ctx, &items[0], target.Kind)
}

// noQueue reads an empty queue, for a library that was given none.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - playback.Saved: a queue with no items and no current entry.
//   - error: always nil.
func noQueue(context.Context) (playback.Saved, error) {
	return playback.Saved{
		Items: nil, Order: nil, Current: -1, Position: 0, Volume: 0, Repeat: playback.RepeatOff, Shuffle: false,
	}, nil
}
