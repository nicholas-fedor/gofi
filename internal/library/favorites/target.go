// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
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

// Subject is what a favorite is made of: a row a view shows, such as a favorite of Favorites, a
// play of Recently played, a queue entry or what plays, or a track, an album, an artist or a
// station a listing shows. Kind says what it is. Exactly one of the other fields holds it.
type Subject struct {
	// Favorite is the favorite itself, for a row of Favorites.
	Favorite *Favorite
	// Play is the queue item of a play, for a row of Recently played. Its Ref is the play's, so a
	// station's play names the station by its ID.
	Play *queue.Item
	// Item is the queue item, for a queue entry or what plays.
	Item *queue.Item
	// Station is the station, for a station the user added.
	Station *stations.Station
	// Artist is the artist a listing shows.
	Artist catalog.Artist
	// Album is the album a listing shows.
	Album catalog.Album
	// Track is the track a listing shows.
	Track catalog.Track
	// Kind is what the subject is.
	Kind Kind
}

// Currenter finds the favorite of a queue item, as [Library.Current] does.
type Currenter interface {
	// Current returns the favorite of a queue item of a kind.
	Current(ctx context.Context, item *queue.Item, kind Kind) (Favorite, error)
}

// StationFinder finds a station the user keeps by the ID a play names it with.
type StationFinder interface {
	// Find returns the station the user keeps with an ID, as a play names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
}

// The library marks the favorites of its own database.
var _ Service = (*Library)(nil)

// ErrNoStations is the failure of a station's favorite where gofi keeps no stations.
var ErrNoStations = errors.New("gofi keeps no stations here")

// CurrentIs reports whether a queue item is a favorite. A radio stream is its station, as
// [Library.Current] finds it. An item gofi keeps no favorite of, such as a stream of no station
// the user added, is none.
//
// Parameters:
//   - ctx: bounds the queries.
//   - item: the queue item, such as the current one.
//
// Returns:
//   - bool: whether it is a favorite.
//   - error: the failure to ask the favorites.
func (l *Library) CurrentIs(ctx context.Context, item *queue.Item) (bool, error) {
	fav, err := l.Current(ctx, item, KindTrack)
	if err != nil {
		return false, nil //nolint:nilerr // An item gofi keeps no favorite of is none.
	}

	found, err := l.Is(ctx, []Key{fav.Key()})
	if err != nil {
		return false, err
	}

	return found[fav.Key()], nil
}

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
//   - error: [queue.ErrNothingPlaying] with no current item, the errors [Library.Current],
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
func (l *Library) UseQueue(saved func(ctx context.Context) (queue.Saved, error)) {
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
//   - error: [queue.ErrNothingPlaying] with no current item, the errors [Library.Current] and
//     [Library.Station] return, or the failure to read the queue.
func (l *Library) resolve(ctx context.Context, target Target) (Favorite, error) {
	if target.Station != "" {
		return l.Station(ctx, target.Station)
	}

	queued, err := l.saved(ctx)
	if err != nil {
		return Favorite{}, err
	}

	items, err := queued.Take(queue.PickCurrent)
	if err != nil {
		return Favorite{}, fmt.Errorf("find the current item: %w", err)
	}

	return l.Current(ctx, &items[0], target.Kind)
}

// Resolve returns the favorite a subject is, or would be once marked.
//
// Parameters:
//   - ctx: bounds the lookups a station or a queue item needs.
//   - lib: finds the favorite of a queue item.
//   - kept: the stations the user keeps, which find a played station by its ID, or nil.
//   - sub: the subject.
//
// Returns:
//   - Favorite: the favorite.
//   - error: [ErrNoStations] for a played station without kept, or why the subject is no
//     favorite gofi keeps.
func Resolve(ctx context.Context, lib Currenter, kept StationFinder, sub *Subject) (Favorite, error) {
	switch {
	case sub.Favorite != nil:
		return *sub.Favorite, nil
	case sub.Item != nil:
		fav, err := lib.Current(ctx, sub.Item, KindTrack)
		if err != nil {
			return Favorite{}, fmt.Errorf("find favorite: %w", err)
		}

		return fav, nil
	case sub.Play != nil && sub.Kind == KindStation:
		if kept == nil {
			return Favorite{}, ErrNoStations
		}

		station, err := kept.Find(ctx, sub.Play.Ref)
		if err != nil {
			return Favorite{}, fmt.Errorf("find station: %w", err)
		}

		return FromStation(&station), nil
	case sub.Play != nil:
		return FromItem(sub.Play, KindTrack)
	default:
		return listed(sub)
	}
}

// listed returns the favorite of a subject a listing shows: a track, an album, an artist or a
// station of the Radio view.
//
// Parameters:
//   - sub: the subject.
//
// Returns:
//   - Favorite: the favorite.
//   - error: why the subject is no favorite gofi keeps.
func listed(sub *Subject) (Favorite, error) {
	switch sub.Kind {
	case KindAlbum:
		return FromAlbum(&sub.Album), nil
	case KindArtist:
		return FromArtist(&sub.Artist), nil
	case KindStation:
		return FromStation(sub.Station), nil
	case KindTrack, AnyKind:
		item := queue.ItemOf(sub.Track)

		return FromItem(&item, KindTrack)
	default:
		return Favorite{}, ErrBadKind
	}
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
