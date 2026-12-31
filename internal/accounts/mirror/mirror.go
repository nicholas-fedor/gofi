// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Kind names one of a source's listings the mirror copies.
type Kind string

// Origin names what a copy is made from. A source keeps its key when it is edited to another server or
// account, and its revision tells the two apart.
type Origin struct {
	// Key is the key of the source, such as subsonic:3.
	Key string
	// Revision is the source's revision, as [source.Connection] gives it.
	Revision int64
}

// Store holds the copies of the music servers' listings.
type Store struct {
	// db is the open store.
	db *store.Store
	// now reads the time a copy is made at.
	now func() time.Time
	// articles returns the articles names sort without, read as each write starts.
	articles func() catalog.Articles
	// keyed counts how often the names in the copies were keyed again.
	keyed atomic.Int64
	// confirmed counts how often a server's albums were found to be as the copy of them has them.
	confirmed atomic.Int64
}

// State is what the mirror says of the copy of one listing.
type State struct {
	// Synced is when the copy was made, or when an album copy was last found to be as the server has the albums.
	Synced time.Time
	// Marker is what the server said of its library then.
	Marker string
	// Digest sums up the albums of an album copy with their order, or the albums a track copy was made beside.
	Digest string
}

// Fill writes a new copy of one of a source's listings. The listings read the copy before it
// until [Fill.Done] makes the new one theirs.
type Fill struct {
	// store holds the copies.
	store *Store
	// kind is the listing.
	kind Kind
	// from is the source the copy is made from.
	from Origin
	// gen is the generation the copy is written under.
	gen int64
}

const (
	// heldGen selects the generation of the whole copy of a source's kind, given the source and the kind. It
	// selects a copy made at any revision, and no row while the mirror has no whole copy.
	heldGen = "SELECT gen FROM mirror_state WHERE source = ? AND kind = ?"
	// listedGen selects the generation the listings of a source's kind read, given the source, the kind, and
	// the source's revision. A copy made at another revision does not count.
	listedGen = heldGen + " AND revision = ?"
)

// The listings the mirror copies.
const (
	// Albums is a source's albums, which its artists are derived from.
	Albums Kind = "albums"
	// Tracks is a source's tracks.
	Tracks Kind = "tracks"
)

// ErrNoCopy is returned for a listing the mirror has no whole copy of yet.
var ErrNoCopy = errors.New("no copy of the listing")

// New returns the store of the copies in db.
//
// Parameters:
//   - db: the open store.
//
// Returns:
//   - *Store: the store.
func New(db *store.Store) *Store {
	return &Store{
		db: db, now: time.Now, articles: catalog.DefaultArticles, keyed: atomic.Int64{}, confirmed: atomic.Int64{},
	}
}

// Catalog returns the listings of one source.
//
// Parameters:
//   - from: the source.
//
// Returns:
//   - *Catalog: the listings.
func (s *Store) Catalog(from Origin) *Catalog {
	return &Catalog{
		db: s.db, tracks: catalog.Kept[copyVersion, trackListing, int64]{},
		albums: catalog.Kept[copyVersion, albumListing, catalog.Album]{},
		from:   from, keyed: &s.keyed, confirmed: &s.confirmed,
	}
}

// Fill starts a new copy of one of a source's listings, deleting what an unfinished copy left
// behind first. One copy of a listing is written at a time.
//
// Parameters:
//   - ctx: bounds the write.
//   - from: the source.
//   - kind: the listing.
//
// Returns:
//   - *Fill: the copy to write.
//   - error: the write failure.
func (s *Store) Fill(ctx context.Context, from Origin, kind Kind) (*Fill, error) {
	fill := &Fill{store: s, from: from, kind: kind, gen: s.now().UnixNano()}

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		var held int64

		// The new generation is above the one the listings read, whatever the clock says.
		err := tx.QueryRowContext(ctx, heldGen, from.Key, string(kind)).Scan(&held)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read the copy's generation: %w", err)
		}

		fill.gen = max(fill.gen, held+1)

		return fill.keepHeld(ctx, tx)
	})
	if err != nil {
		return nil, fmt.Errorf("start a copy of %s's %s: %w", from.Key, kind, err)
	}

	return fill, nil
}

// Prune deletes every copy but those of the sources named, at the revision each is at.
//
// Parameters:
//   - ctx: bounds the write.
//   - keep: the revisions of the sources whose copies stay, by source key.
//
// Returns:
//   - error: the write failure.
func (s *Store) Prune(ctx context.Context, keep map[string]int64) error {
	// A nil map encodes as null, and NOT IN over json_each('null') deletes nothing.
	if keep == nil {
		keep = map[string]int64{}
	}

	// A map of strings to integers always encodes, so Marshal cannot fail.
	kept, _ := json.Marshal(keep)

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"DELETE FROM mirror_state WHERE (source, revision) NOT IN (SELECT key, value FROM json_each(?))",
			string(kept))
		if err != nil {
			return err //nolint:wrapcheck // The wrap below names the write.
		}

		// The sources to delete come from the index alone, which spares a read of every server's tracks.
		for _, statement := range []string{
			`DELETE FROM mirror_albums WHERE source IN (
				SELECT source FROM mirror_albums EXCEPT SELECT source FROM mirror_state WHERE kind = 'albums')`,
			`DELETE FROM mirror_tracks WHERE source IN (
				SELECT source FROM mirror_tracks EXCEPT SELECT source FROM mirror_state WHERE kind = 'tracks')`,
		} {
			_, err = tx.ExecContext(ctx, statement)
			if err != nil {
				return err //nolint:wrapcheck // The wrap below names the write.
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("delete the copies no source lists: %w", err)
	}

	return nil
}

// State returns what the mirror says of the copy of one of a source's listings.
//
// Parameters:
//   - ctx: bounds the query.
//   - from: the source.
//   - kind: the listing.
//
// Returns:
//   - State: the copy's marker and when it was made.
//   - error: [ErrNoCopy] while the mirror has no whole copy made at the source's revision, or the query failure.
func (s *Store) State(ctx context.Context, from Origin, kind Kind) (State, error) {
	var (
		marker, digest string
		synced         int64
	)

	err := s.db.Read().QueryRowContext(ctx,
		"SELECT marker, digest, synced FROM mirror_state WHERE source = ? AND kind = ? AND revision = ?",
		from.Key, string(kind), from.Revision).Scan(&marker, &digest, &synced)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return State{Synced: time.Time{}, Marker: "", Digest: ""}, ErrNoCopy
	case err != nil:
		return State{Synced: time.Time{}, Marker: "", Digest: ""},
			fmt.Errorf("read the copy of %s's %s: %w", from.Key, kind, err)
	default:
		return State{Synced: time.Unix(synced, 0), Marker: marker, Digest: digest}, nil
	}
}

// UseArticles has the copies key names by the articles in force when each write starts, in place of
// the default list. Call it before the store is used.
//
// Parameters:
//   - articles: returns the articles names sort without.
func (s *Store) UseArticles(articles func() catalog.Articles) {
	s.articles = articles
}

// Albums adds albums to the copy. The copy lists its albums by when they were added in the order
// they are handed over, so the newest come first.
//
// Parameters:
//   - ctx: bounds the write.
//   - albums: the albums that follow the ones added before, in the server's order of its newest
//     albums.
//
// Returns:
//   - error: the write failure.
func (f *Fill) Albums(ctx context.Context, albums []catalog.Album) error {
	err := f.store.db.Write(ctx, func(tx *sql.Tx) error {
		articles := f.store.articles()

		insert, err := tx.PrepareContext(ctx, `
			INSERT INTO mirror_albums
				(source, gen, ref, who, who_key, artist_ref, album, album_sort, album_key, year, tracks, duration_ms,
					genre, added)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err //nolint:wrapcheck // The wrap below names the write.
		}

		defer func() { _ = insert.Close() }()

		for i := range albums {
			album := &albums[i]

			_, err = insert.ExecContext(ctx, f.from.Key, f.gen, []byte(album.Ref), album.Artist,
				articles.SortKey(album.Artist, ""), album.ArtistRef, album.Title, album.SortTitle,
				articles.SortKey(album.Title, album.SortTitle),
				album.Year, album.Tracks, album.Duration.Milliseconds(), album.Genre, addedOf(album.Added))
			if err != nil {
				return err //nolint:wrapcheck // The wrap below names the write.
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("copy albums of %s: %w", f.from.Key, err)
	}

	return nil
}

// Done makes the copy the one the listings read, and deletes the copy before it.
//
// Parameters:
//   - ctx: bounds the write.
//   - marker: what the server said of its library as the copy was made.
//   - digest: sums up the albums of the copy, or of the album copy a track copy was made beside.
//
// Returns:
//   - error: the write failure.
func (f *Fill) Done(ctx context.Context, marker, digest string) error {
	err := f.store.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO mirror_state (source, kind, gen, marker, digest, synced, revision)
				VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (source, kind) DO UPDATE SET gen = excluded.gen, marker = excluded.marker,
				digest = excluded.digest, synced = excluded.synced, revision = excluded.revision`,
			f.from.Key, string(f.kind), f.gen, marker, digest, f.store.now().Unix(), f.from.Revision)
		if err != nil {
			return err //nolint:wrapcheck // The wrap below names the write.
		}

		return f.keepHeld(ctx, tx)
	})
	if err != nil {
		return fmt.Errorf("finish the copy of %s's %s: %w", f.from.Key, f.kind, err)
	}

	return nil
}

// Tracks adds tracks to the copy.
//
// Parameters:
//   - ctx: bounds the write.
//   - tracks: the tracks, in any order, each with when the server added it.
//
// Returns:
//   - error: the write failure.
func (f *Fill) Tracks(ctx context.Context, tracks []catalog.DatedTrack) error {
	err := f.store.db.Write(ctx, func(tx *sql.Tx) error {
		articles := f.store.articles()

		insert, err := tx.PrepareContext(ctx, `
			INSERT INTO mirror_tracks (gen, `+store.TrackColumns+`, genre, added, title_sort, title_key, artist_key,
				album_key)
			VALUES (?, `+store.TrackValues+`, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err //nolint:wrapcheck // The wrap below names the write.
		}

		defer func() { _ = insert.Close() }()

		for i := range tracks {
			track := tracks[i].Track

			track.Source = f.from.Key

			args := append([]any{f.gen}, store.TrackArgs(&track)...)

			_, err = insert.ExecContext(ctx, append(args, track.Genre, addedOf(tracks[i].Added),
				tracks[i].SortTitle, articles.SortKey(track.Title, tracks[i].SortTitle),
				articles.SortKey(track.Artist, ""),
				articles.SortKey(track.Album, ""))...)
			if err != nil {
				return err //nolint:wrapcheck // The wrap below names the write.
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("copy tracks of %s: %w", f.from.Key, err)
	}

	return nil
}

// keepHeld deletes the source's rows of the listing's table except those of the generation the
// listings read. The deleted rows are what an unfinished copy left behind, or the copy before the
// one the listings now read.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write.
//
// Returns:
//   - error: the write failure.
func (f *Fill) keepHeld(ctx context.Context, tx *sql.Tx) error {
	table := "mirror_albums"
	if f.kind == Tracks {
		table = "mirror_tracks"
	}

	_, err := tx.ExecContext(ctx,
		"DELETE FROM "+table+" WHERE source = ? AND gen IS NOT ("+heldGen+")", f.from.Key, f.from.Key, string(f.kind))
	if err != nil {
		return fmt.Errorf("delete old rows: %w", err)
	}

	return nil
}

// addedOf returns a time as the added column keeps it.
//
// Parameters:
//   - added: when the server added the row, or the zero time when unknown.
//
// Returns:
//   - int64: the time in Unix nanoseconds, or 0 for the zero time.
func addedOf(added time.Time) int64 {
	if added.IsZero() {
		return 0
	}

	return added.UnixNano()
}
