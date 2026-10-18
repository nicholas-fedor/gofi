// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Favorite is one favorite: what it is, where it plays from, and the snapshot gofi shows of it.
type Favorite struct {
	// Added is when the user marked it.
	Added time.Time
	// StationAdded is when a station favorite's station was added to gofi, which tells it from a
	// later station that takes its ID, or the zero time for the other kinds.
	StationAdded time.Time
	// Source is the key of the source it plays from, such as local, navidrome:3, podcast or
	// radio.
	Source string
	// Ref identifies it within its source: a track's ref in the queue, an album's ref, an
	// artist's ref or name, or a station's ID. It is opaque and never an address.
	Ref string
	// Title is a track's or an album's title, an artist's name, or a station's name.
	Title string
	// Artist is the track's or the album's artist, or "" when unknown or for an artist or a
	// station.
	Artist string
	// Album is a track's album, or "" when unknown.
	Album string
	// AlbumRef is a track's or an album's album ref in its source, or "" when unknown.
	AlbumRef string
	// Year is the release year, or 0 when unknown.
	Year int
	// Duration is a track's or an album's length, or 0 when unknown.
	Duration time.Duration
	// Kind is what it is.
	Kind Kind
	// Availability tells whether it can still play.
	Availability playlists.Availability
}

// Key identifies a favorite, as the rows of a listing name what they show.
type Key struct {
	// Source is the key of the source.
	Source string
	// Ref identifies the item within its source.
	Ref string
	// Kind is what the item is.
	Kind Kind
}

// Library keeps the favorites of a database. The running gofi holds one, and so does a command
// that runs without it, under the instance lock.
type Library struct {
	// db is the database.
	db *store.Store
	// checker tells which favorites can still play.
	checker Checker
	// now tells the time of a change.
	now func() time.Time
}

var (
	// ErrBadKind is returned for a kind other than track, album, artist and station.
	ErrBadKind = errors.New("a favorite is a track, an album, an artist or a station")
	// ErrNotKept is returned for an item that cannot be a favorite of its kind, such as one of no
	// source, or a radio stream as a track.
	ErrNotKept = errors.New("that cannot be a favorite")
	// ErrAddress is returned for a ref that is an address, which a favorite never keeps.
	ErrAddress = errors.New("a favorite never keeps an address")
	// ErrNoAlbum is returned for the album of an item that names none.
	ErrNoAlbum = errors.New("the track names no album")
	// ErrNoArtist is returned for the artist of an item that names none.
	ErrNoArtist = errors.New("the track names no artist")
)

// NewLibrary returns the favorites of db, which tells which favorites can still play from what
// db records and the local files.
//
// Parameters:
//   - db: the database.
//
// Returns:
//   - *Library: the favorites.
func NewLibrary(db *store.Store) *Library {
	return &Library{db: db, checker: NewChecker(db, os.Stat), now: time.Now}
}

// Add marks a favorite, with the snapshot it carries. Marking a favorite again leaves the one
// kept as it was, except a station favorite whose station was removed and whose ID a station
// added later took: marking the later station replaces it, as a fresh favorite.
//
// Parameters:
//   - ctx: bounds the write.
//   - fav: the favorite, as [FromItem], [FromAlbum], [FromArtist] or [FromStation] make it.
//
// Returns:
//   - bool: whether it was not a favorite before.
//   - error: [ErrBadKind], [ErrNotKept], [ErrAddress], or the write failure.
func (l *Library) Add(ctx context.Context, fav *Favorite) (bool, error) {
	err := check(fav)
	if err != nil {
		return false, fmt.Errorf("add favorite: %w", err)
	}

	var added int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `INSERT INTO favorites (kind, source, ref, title, artist, album,
			album_ref, year, duration_ms, station_added, added) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (kind, source, ref) DO UPDATE SET title = excluded.title,
				station_added = excluded.station_added, added = excluded.added
			WHERE favorites.kind = 'station' AND favorites.station_added != excluded.station_added`,
			fav.Kind.String(), fav.Source, []byte(fav.Ref), fav.Title, fav.Artist, fav.Album, cleanRef(fav.AlbumRef),
			fav.Year, fav.Duration.Milliseconds(), unixOrZero(fav.StationAdded), l.now().Unix())
		if execErr != nil {
			return fmt.Errorf("insert favorite: %w", execErr)
		}

		added, execErr = res.RowsAffected()
		if execErr != nil {
			return fmt.Errorf("insert favorite: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("add favorite: %w", err)
	}

	return added > 0, nil
}

// Remove unmarks a favorite.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the favorite's kind, source and ref.
//
// Returns:
//   - bool: whether it was a favorite.
//   - error: the write failure.
func (l *Library) Remove(ctx context.Context, key Key) (bool, error) {
	var removed int64

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `DELETE FROM favorites WHERE kind = ? AND source = ? AND ref = ?`,
			key.Kind.String(), key.Source, []byte(key.Ref))
		if execErr != nil {
			return fmt.Errorf("delete favorite: %w", execErr)
		}

		removed, execErr = res.RowsAffected()
		if execErr != nil {
			return fmt.Errorf("delete favorite: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("remove favorite: %w", err)
	}

	return removed > 0, nil
}

// Toggle marks a favorite, or unmarks it when it is one, as the favorites say it is now, so a
// press never acts on a mark that is out of date.
//
// Parameters:
//   - ctx: bounds the queries.
//   - fav: the favorite.
//
// Returns:
//   - bool: whether it is a favorite now.
//   - error: the query or write failure.
func (l *Library) Toggle(ctx context.Context, fav *Favorite) (bool, error) {
	key := fav.Key()

	found, err := l.Is(ctx, []Key{key})
	if err != nil {
		return false, fmt.Errorf("find favorite: %w", err)
	}

	if found[key] {
		_, err = l.Remove(ctx, key)

		return false, err
	}

	_, err = l.Add(ctx, fav)

	return true, err
}

// UseChecker replaces how the library tells which favorites can still play, such as with a
// check that also asks which sources the running gofi registered.
//
// Parameters:
//   - checker: the check.
func (l *Library) UseChecker(checker Checker) {
	l.checker = checker
}

// Key returns the favorite's kind, source and ref.
//
// Returns:
//   - Key: the key.
func (f *Favorite) Key() Key {
	return Key{Source: f.Source, Ref: f.Ref, Kind: f.Kind}
}

// unixOrZero returns a time in Unix seconds.
//
// Parameters:
//   - at: the time.
//
// Returns:
//   - int64: the seconds, or 0 for the zero time.
func unixOrZero(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}

	return at.Unix()
}
