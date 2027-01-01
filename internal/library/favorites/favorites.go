// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Favorite is one favorite, with what it is, where it plays from, and the snapshot gofi shows of
// it.
type Favorite struct {
	// Added is when the user marked it.
	Added time.Time
	// Source is the key of the source it plays from, such as local, subsonic:3, podcast, or radio.
	Source string
	// Ref identifies it within its source. It is a track's ref in the queue, an album's ref, an
	// artist's ref or name, or a station's ID. It is opaque and never an address.
	Ref string
	// Title is a track's or an album's title, an artist's name, or a station's name.
	Title string
	// Artist is the track's or the album's artist, or "" when unknown or for an artist or a
	// station.
	Artist string
	// ArtistRef is a track's or an album's album artist ref in its source, or "" when unknown or
	// for an artist or a station.
	ArtistRef string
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

// Key identifies a favorite.
type Key struct {
	// Source is the key of the source.
	Source string
	// Ref identifies the item within its source.
	Ref string
	// Kind is what the item is.
	Kind Kind
}

// Library keeps the favorites of a database. The running gofi holds one, and so does a command that
// runs without it, under the instance lock.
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
	// since tells when a source began to give the library it gives now, by the source's key.
	since func(key string) time.Time
	// servers finds the servers that keep the favorites of their items, or is nil without the
	// running gofi.
	servers Servers
}

// Kind is what a favorite is.
type Kind int

// The kinds of favorite.
const (
	// AnyKind stands for every kind, in [Library.List].
	AnyKind Kind = iota
	// KindTrack is a track or a podcast episode.
	KindTrack
	// KindAlbum marks an album of a source.
	KindAlbum
	// KindArtist marks an album artist of a source.
	KindArtist
	// KindStation is a radio station the user added.
	KindStation
)

var (
	// errBadKind is returned for a kind other than track, album, artist, and station.
	errBadKind = refusal.New("a favorite is a track, an album, an artist or a station")
	// errNotKept is returned for an item that cannot be a favorite of its kind, such as one of no
	// source, or a radio stream as a track.
	errNotKept = refusal.New("that cannot be a favorite")
	// errAddress is returned for a ref that is an address, which a favorite never keeps.
	errAddress = refusal.New("a favorite never keeps an address")
	// ErrNoAlbum is returned for the album of an item that names none.
	ErrNoAlbum = refusal.New("the track names no album")
	// errNoArtist is returned for the artist of an item that names none.
	errNoArtist = refusal.New("the track names no artist")
)

// NewLibrary returns the favorites of db, and checker tells which of them can still play.
//
// A target with no station name marks the current item of the queue, which the library reads
// through the function passed in. The running gofi passes its controller's queue, and a command
// that runs without it passes the saved queue.
//
// Parameters:
//   - db: the database.
//   - saved: reads the queue whose current item a target names.
//   - checker: tells which favorites can still play, such as a [StoreChecker] of db.
//
// Returns:
//   - *Library: the favorites.
func NewLibrary(db *store.Store, saved func(ctx context.Context) (queue.Saved, error), checker Checker) *Library {
	return &Library{
		db: db, checker: checker, now: time.Now, changed: func() {}, saved: saved,
		since: func(string) time.Time { return time.Time{} }, servers: nil,
	}
}

// OnChange names what hears of each change the library makes, such as the TUI, which lists the
// favorites again. It is called before the library is used, and a library without one tells
// nothing.
//
// Parameters:
//   - changed: hears of each change.
func (l *Library) OnChange(changed func()) {
	l.changed = changed
}

// Remove unmarks a favorite, on the server first where a server keeps it.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - key: the favorite's kind, source, and ref.
//
// Returns:
//   - bool: whether it was a favorite.
//   - error: the failures [Library.Toggle] returns.
func (l *Library) Remove(ctx context.Context, key Key) (bool, error) {
	err := l.onServers(ctx, []Key{key}, source.Starrer.Unstar)
	if err != nil {
		return false, err
	}

	var removed int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		removed, execErr = deleteRow(ctx, tx, key)

		return execErr
	})
	if err != nil {
		return false, fmt.Errorf("remove favorite: %w", err)
	}

	if removed > 0 {
		l.changed()
	}

	return removed > 0, nil
}

// add marks a favorite and stores its snapshot, on the server first where a server keeps it.
//
// Marking a favorite again leaves the one kept as it was.
//
// Parameters:
//   - ctx: bounds the requests and the write.
//   - fav: the favorite from [Resolve], [FromAlbum], or [FromStation].
//
// Returns:
//   - bool: whether it was not a favorite before.
//   - error: a refusal of the kind, a refusal of what cannot be a favorite, a refusal of an
//     address, the failures of a server's favorite [Library.Toggle] returns, or the write failure.
func (l *Library) add(ctx context.Context, fav *Favorite) (bool, error) {
	err := check(fav)
	if err != nil {
		return false, fmt.Errorf("add favorite: %w", err)
	}

	err = l.onServers(ctx, []Key{fav.Key()}, source.Starrer.Star)
	if err != nil {
		return false, err
	}

	var added int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		added, execErr = l.insertRow(ctx, tx, fav)

		return execErr
	})
	if err != nil {
		return false, fmt.Errorf("add favorite: %w", err)
	}

	if added > 0 {
		l.changed()
	}

	return added > 0, nil
}

// insertRow writes a favorite in a transaction unless it is one already, marked when the favorite
// says, or now.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the transaction.
//   - fav: the favorite, checked.
//
// Returns:
//   - int64: 1 for a favorite written, or 0 for one that was a favorite before.
//   - error: the write failure.
func (l *Library) insertRow(ctx context.Context, tx *sql.Tx, fav *Favorite) (int64, error) {
	added, err := store.Affected(ctx, tx, `INSERT INTO favorites (kind, source, ref, title, artist, artist_ref,
		album, album_ref, year, duration_ms, added) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind, source, ref) DO NOTHING`,
		fav.Kind.String(), fav.Source, []byte(fav.Ref), fav.Title, fav.Artist, cleanRef(fav.ArtistRef), fav.Album,
		cleanRef(fav.AlbumRef), fav.Year, fav.Duration.Milliseconds(), cmp.Or(fav.Added, l.now()).Unix())
	if err != nil {
		return 0, fmt.Errorf("insert favorite: %w", err)
	}

	return added, nil
}

// Key returns the favorite's kind, source, and ref.
//
// Returns:
//   - Key: the key.
func (f *Favorite) Key() Key {
	return Key{Source: f.Source, Ref: f.Ref, Kind: f.Kind}
}

// Kinds lists the kinds of favorite, in the order a listing of every kind groups them.
//
// Returns:
//   - []Kind: track, album, artist, and station.
func Kinds() []Kind {
	return []Kind{KindTrack, KindAlbum, KindArtist, KindStation}
}

// ParseKind returns the kind a name names.
//
// Parameters:
//   - name: track, album, artist, or station.
//
// Returns:
//   - Kind: the kind.
//   - error: a refusal of any other name.
func ParseKind(name string) (Kind, error) {
	for _, kind := range Kinds() {
		if kind.String() == name {
			return kind, nil
		}
	}

	return AnyKind, fmt.Errorf("%w: %q", errBadKind, name)
}

// String names a kind as the database, the IPC protocol, and the CLI name it.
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

// deleteRow deletes the favorite with a key in a transaction.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the transaction.
//   - key: the favorite's kind, source, and ref.
//
// Returns:
//   - int64: 1 for a favorite deleted, or 0 for none.
//   - error: the write failure.
func deleteRow(ctx context.Context, tx *sql.Tx, key Key) (int64, error) {
	removed, err := store.Affected(ctx, tx, `DELETE FROM favorites WHERE kind = ? AND source = ? AND ref = ?`,
		key.Kind.String(), key.Source, []byte(key.Ref))
	if err != nil {
		return 0, fmt.Errorf("delete favorite: %w", err)
	}

	return removed, nil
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

// StreamKey returns the key a queued radio stream is marked under. The key has the stream's address
// as its ref, in the place of a station's ID. No station's ID takes that place, since an ID is
// digits alone.
//
// Parameters:
//   - rawURL: the stream address.
//
// Returns:
//   - Key: the key.
func StreamKey(rawURL string) Key {
	return Key{Source: source.RadioKey, Ref: rawURL, Kind: KindStation}
}

// stream reports whether a key is a queued radio stream's.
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

// stationKey returns the key of a station the user added.
//
// Parameters:
//   - id: the station's ID.
//
// Returns:
//   - Key: the key.
func stationKey(id int64) Key {
	return Key{Source: source.RadioKey, Ref: strconv.FormatInt(id, 10), Kind: KindStation}
}
