// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Favorite is one favorite: what it is, where it plays from, and the snapshot gofi shows of it.
type Favorite struct {
	// Added is when the user marked it.
	Added time.Time
	// Source is the key of the source it plays from, such as local, subsonic:3, podcast or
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
	Availability availability.Availability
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
	// changed hears of each change the library makes.
	changed func()
	// saved reads the queue whose current item a target names.
	saved func(ctx context.Context) (queue.Saved, error)
}

// Kind is what a favorite is.
type Kind int

// The kinds of favorite.
const (
	// AnyKind stands for every kind, in [Library.List].
	AnyKind Kind = iota
	// KindTrack is a track or a podcast episode.
	KindTrack
	// KindAlbum is an album.
	KindAlbum
	// KindArtist is an artist.
	KindArtist
	// KindStation is a radio station the user added.
	KindStation
)

var (
	// ErrBadKind is returned for a kind other than track, album, artist and station.
	ErrBadKind = refusal.New("a favorite is a track, an album, an artist or a station")
	// ErrNotKept is returned for an item that cannot be a favorite of its kind, such as one of no
	// source, or a radio stream as a track.
	ErrNotKept = refusal.New("that cannot be a favorite")
	// ErrAddress is returned for a ref that is an address, which a favorite never keeps.
	ErrAddress = refusal.New("a favorite never keeps an address")
	// ErrNoAlbum is returned for the album of an item that names none.
	ErrNoAlbum = refusal.New("the track names no album")
	// ErrNoArtist is returned for the artist of an item that names none.
	ErrNoArtist = refusal.New("the track names no artist")
)

// NewLibrary returns the favorites of db, which tells which favorites can still play from what
// db records and the local files.
//
// A target that names no station marks the current item of the queue saved reads. The running
// gofi passes its controller's queue, and a command that runs without it passes the saved queue.
//
// Parameters:
//   - db: the database.
//   - saved: reads the queue whose current item a target names.
//
// Returns:
//   - *Library: the favorites.
func NewLibrary(db *store.Store, saved func(ctx context.Context) (queue.Saved, error)) *Library {
	return &Library{db: db, checker: newChecker(db, os.Stat), now: time.Now, changed: func() {}, saved: saved}
}

// Add marks a favorite, with the snapshot it carries. Marking a favorite again leaves the one kept
// as it was. The exception is a station favorite whose station was removed and whose ID a station
// added later took. Marking the later station replaces it as a fresh favorite.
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
		var execErr error

		added, execErr = store.Affected(ctx, tx, `INSERT INTO favorites (kind, source, ref, title, artist, album,
			album_ref, year, duration_ms, added) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (kind, source, ref) DO NOTHING`,
			fav.Kind.String(), fav.Source, []byte(fav.Ref), fav.Title, fav.Artist, fav.Album, cleanRef(fav.AlbumRef),
			fav.Year, fav.Duration.Milliseconds(), l.now().Unix())
		if execErr != nil {
			return fmt.Errorf("insert favorite: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("add favorite: %w", err)
	}

	if added > 0 {
		l.changed()
	}

	return added > 0, nil
}

// OnChange names what hears of each change the library makes, such as the TUI. The TUI lists the
// favorites again. It is set before the library is used, and a library given none tells nothing.
//
// Parameters:
//   - changed: hears of each change.
func (l *Library) OnChange(changed func()) {
	l.changed = changed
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
		var execErr error

		removed, execErr = store.Affected(ctx, tx, `DELETE FROM favorites WHERE kind = ? AND source = ? AND ref = ?`,
			key.Kind.String(), key.Source, []byte(key.Ref))
		if execErr != nil {
			return fmt.Errorf("delete favorite: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return false, fmt.Errorf("remove favorite: %w", err)
	}

	if removed > 0 {
		l.changed()
	}

	return removed > 0, nil
}

// Toggle marks a favorite, or unmarks it when it is one. It goes by what the favorites say now, so
// a press never acts on a mark that is out of date.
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

// Kinds lists the kinds of favorite, in the order a listing of every kind groups them.
//
// Returns:
//   - []Kind: track, album, artist and station.
func Kinds() []Kind {
	return []Kind{KindTrack, KindAlbum, KindArtist, KindStation}
}

// ParseKind returns the kind a name names.
//
// Parameters:
//   - name: track, album, artist or station.
//
// Returns:
//   - Kind: the kind.
//   - error: [ErrBadKind] for any other name.
func ParseKind(name string) (Kind, error) {
	for _, kind := range Kinds() {
		if kind.String() == name {
			return kind, nil
		}
	}

	return AnyKind, fmt.Errorf("%w: %q", ErrBadKind, name)
}

// String names a kind as the database, the IPC protocol and the CLI name it.
//
// Returns:
//   - string: track, album, artist, station, or any for [AnyKind].
func (k Kind) String() string {
	switch k {
	case AnyKind:
		return "any"
	case KindTrack:
		return "track"
	case KindAlbum:
		return "album"
	case KindArtist:
		return "artist"
	case KindStation:
		return "station"
	default:
		return "unknown"
	}
}

// TrackKey returns the key of a track.
//
// Parameters:
//   - key: the key of the track's source.
//   - ref: the track's Ref.
//
// Returns:
//   - Key: the key.
func TrackKey(key, ref string) Key {
	return Key{Source: key, Ref: ref, Kind: KindTrack}
}

// AlbumKey returns the key of an album.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - Key: the key.
func AlbumKey(album *catalog.Album) Key {
	return Key{Source: album.Source, Ref: album.Ref, Kind: KindAlbum}
}

// ArtistKey returns the key of an artist.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - Key: the key.
func ArtistKey(artist *catalog.Artist) Key {
	return Key{Source: artist.Source, Ref: artist.Ref, Kind: KindArtist}
}

// StreamKey returns the key a queued radio stream is marked under. The key holds its stream address
// in a station's place. No station's ID takes that place, since an ID is digits alone.
//
// Parameters:
//   - rawURL: the stream address, as the queue item holds it.
//
// Returns:
//   - Key: the key.
func StreamKey(rawURL string) Key {
	return Key{Source: source.RadioKey, Ref: rawURL, Kind: KindStation}
}

// stream reports whether a key is a queued radio stream's, as [StreamKey] returns it: a station's
// key whose ref is no station's ID.
//
// Returns:
//   - bool: whether it is.
func (k Key) stream() bool {
	if k.Kind != KindStation || k.Source != source.RadioKey {
		return false
	}

	_, err := strconv.ParseInt(k.Ref, 10, 64)

	return err != nil
}

// StationKey returns the key of a station the user added.
//
// Parameters:
//   - id: the station's ID.
//
// Returns:
//   - Key: the key.
func StationKey(id int64) Key {
	return Key{Source: source.RadioKey, Ref: strconv.FormatInt(id, 10), Kind: KindStation}
}
