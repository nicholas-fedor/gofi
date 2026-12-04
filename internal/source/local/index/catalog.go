// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Catalog is the [source.Browser] of the local files in the index. It lists their artists,
// albums and tracks a page at a time and searches their tags.
//
// An album groups the tracks that share an album title and an album artist, or a track artist
// for tracks without one. Its ref is that artist and the title joined by the ASCII unit
// separator. A track's ref is its file path, and an artist's ref is its name. A Catalog is safe
// for concurrent use.
type Catalog struct {
	// db is the index.
	db *store.Store
	// key is the source key the catalog's artists, albums and tracks carry, such as "local".
	key string
}

const (
	// albumArtist groups a track under its album artist, or its artist when that is not set.
	albumArtist = "CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END"
	// byArtist selects the tracks grouped under one artist, given the artist twice. The IN test
	// lets SQLite find the rows through the tracks_album index.
	byArtist = "t.album_artist IN (?, '') AND " + albumArtist + " = ?"
	// albumOrder breaks ties between albums by artist and then title, ignoring ASCII case. Then
	// it orders by the exact names, so every page of a listing is stable.
	albumOrder = "who COLLATE NOCASE, t.album COLLATE NOCASE, who, t.album"
	// albumTotals sums up an album's tracks for an album row: the latest year, the track count,
	// the length in milliseconds, the genre, and the latest file change in Unix nanoseconds. The
	// genre is the greatest of the tracks' genres. That is the one genre they share when they
	// agree. An empty genre loses to any other.
	albumTotals = "MAX(t.year), COUNT(*), SUM(t.duration_ms), MAX(t.genre), MAX(t.mtime)"
)

// The ORDER BY terms of the album orders, over the albums table. Each ends with the artist
// order below, so every page of a listing is stable. Names compare ignoring ASCII case, and
// then exactly. An album missing what an order sorts by comes after every album that has it.
const (
	// artistOrder lists the albums by artist and then title, the albums without an artist last.
	artistOrder = "a.who = '', a.who COLLATE NOCASE, a.album COLLATE NOCASE, a.who, a.album"
	// addedOrder lists the albums with the latest change to any of their files first.
	addedOrder = "a.added DESC, " + artistOrder
	// nameOrder lists the albums by title, the albums without a title last.
	nameOrder = "a.album = '', a.album COLLATE NOCASE, a.album, " + artistOrder
	// yearOrder lists the albums by the latest year of their tracks, which is the year an album
	// carries. It lists the oldest first and then by title. Albums without a year have year 0,
	// and come last.
	yearOrder = "a.year = 0, a.year, " + nameOrder
)

// errBadAlbumRef is returned by [Catalog.AlbumTracks] for a ref that no listing returns.
var errBadAlbumRef = errors.New("malformed album ref")

// Catalog serves browsing, the artist and track listings, and search.
var (
	_ source.Browser       = (*Catalog)(nil)
	_ source.ArtistBrowser = (*Catalog)(nil)
	_ source.TrackBrowser  = (*Catalog)(nil)
)

// NewCatalog returns the catalog of the local files in db.
//
// Parameters:
//   - db: the index.
//   - key: the source key the local source is registered under, such as "local".
//
// Returns:
//   - *Catalog: the catalog.
func NewCatalog(db *store.Store, key string) *Catalog {
	return &Catalog{db: db, key: key}
}

// AlbumTracks returns the local tracks of the album whose ref [Catalog.Albums] or
// [Catalog.Search] returned, by disc, track number and path.
//
// Parameters:
//   - ctx: bounds the query.
//   - album: the album's ref.
//
// Returns:
//   - []catalog.Track: the tracks, or none when the index does not hold the album.
//   - error: an error for a ref no listing returns, or the query failure.
func (c *Catalog) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	artist, title, ok := local.SplitAlbumRef(album)
	if !ok {
		return nil, fmt.Errorf("%w: %q", errBadAlbumRef, album)
	}

	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t
		WHERE t.album = ? AND `+byArtist+`
		ORDER BY t.disc_no, t.track_no, t.path`, title, artist, artist)
	if err != nil {
		return nil, fmt.Errorf("list album tracks: %w", err)
	}

	tracks, err := collectTracks(rows)
	if err != nil {
		return nil, fmt.Errorf("list album tracks: %w", err)
	}

	return c.sourceTracks(tracks), nil
}

// Albums returns one page of the local albums, in the order query.Sort names: recently added,
// name, artist or year. Recently added means the latest change to any of an album's files. When
// query.Artist is set, the page holds only the albums of the artist it names. Tracks without an
// album title belong to no album.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page, whose Artist is an artist's name, or "" for every album.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the listing holds.
//   - error: [catalog.ErrBadAlbumQuery], or [catalog.ErrUnsupportedSort] for any other order,
//     such as [catalog.SortPlays]. Both come before any query. Otherwise, the query failure.
func (c *Catalog) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	order, err := albumOrderBy(query.Sort)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	filter, args := albumFilter(&query)

	// The window count runs over the albums before LIMIT applies, so it counts the listing.
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT a.who, a.album, a.year, a.tracks, a.duration_ms, a.genre, a.added, COUNT(*) OVER ()
		FROM albums a
		WHERE `+filter+`
		ORDER BY `+order+`
		LIMIT ? OFFSET ?`, append(args, query.Limit, query.Offset)...)
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list albums: %w", err)
	}

	var total int

	albums, err := c.collectAlbums(rows, &total)
	if err != nil {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("list albums: %w", err)
	}

	// A page past the end has no row to carry the count.
	if len(albums) == 0 && query.Offset > 0 {
		total, err = c.countAlbums(ctx, filter, args)
		if err != nil {
			return catalog.Page[catalog.Album]{}, err
		}
	}

	return catalog.Page[catalog.Album]{Items: albums, Total: total}, nil
}

// Decades lists the decades the indexed albums come from, newest first, each by its first year.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []int: the decades, such as 1990, or none for an index with no dated album.
//   - error: the query failure.
func (c *Catalog) Decades(ctx context.Context) ([]int, error) {
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT DISTINCT a.year / ? * ? FROM albums a
		WHERE a.album != '' AND a.year > 0
		ORDER BY 1 DESC`, catalog.DecadeYears, catalog.DecadeYears)
	if err != nil {
		return nil, fmt.Errorf("list decades: %w", err)
	}

	defer rows.Close()

	var decades []int

	for rows.Next() {
		var decade int

		err = rows.Scan(&decade)
		if err != nil {
			return nil, fmt.Errorf("read decade: %w", err)
		}

		decades = append(decades, decade)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list decades: %w", err)
	}

	return decades, nil
}

// Genres lists the genres the indexed albums carry, in name order.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []string: the genres, or none for an index with no album that names one.
//   - error: the query failure.
func (c *Catalog) Genres(ctx context.Context) ([]string, error) {
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT DISTINCT a.genre FROM albums a
		WHERE a.album != '' AND a.genre != ''
		ORDER BY a.genre COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}

	defer rows.Close()

	var genres []string

	for rows.Next() {
		var genre string

		err = rows.Scan(&genre)
		if err != nil {
			return nil, fmt.Errorf("read genre: %w", err)
		}

		genres = append(genres, genre)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}

	return genres, nil
}

// collectAlbums reads every album row and closes rows. A row holds an album's artist and title.
// The album's totals follow: year, track count, length, genre and latest file change. Then come
// the columns extra scans into. An album's Added is the latest change to any of its files.
//
// Parameters:
//   - rows: the album rows.
//   - extra: where to scan the columns that follow the album's own.
//
// Returns:
//   - []catalog.Album: the albums, in row order.
//   - error: the read failure.
func (c *Catalog) collectAlbums(rows *sql.Rows, extra ...any) ([]catalog.Album, error) {
	defer rows.Close()

	var (
		albums              []catalog.Album
		album               catalog.Album
		durationMS, mtimeNS int64
	)

	dest := append([]any{
		&album.Artist, &album.Title, &album.Year, &album.Tracks, &durationMS, &album.Genre, &mtimeNS,
	}, extra...)

	for rows.Next() {
		err := rows.Scan(dest...)
		if err != nil {
			return nil, fmt.Errorf("read album: %w", err)
		}

		album.Source = c.key
		album.Ref, album.ArtistRef = local.AlbumRef(album.Artist, album.Title), album.Artist
		album.Added = time.Unix(0, mtimeNS)
		// The tracks' lengths can add up past the longest Duration, which the length then is.
		album.Duration, _ = audio.FrameTime(durationMS, int(time.Second/time.Millisecond))
		albums = append(albums, album)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read album: %w", err)
	}

	return albums, nil
}

// countAlbums returns how many albums a listing holds.
//
// Parameters:
//   - ctx: bounds the query.
//   - filter: the condition on the albums table, aliased a, that selects the listing's albums.
//   - args: the arguments of filter.
//
// Returns:
//   - int: the album count.
//   - error: the query failure.
func (c *Catalog) countAlbums(ctx context.Context, filter string, args []any) (int, error) {
	var total int

	err := c.db.Read().QueryRowContext(ctx, `SELECT COUNT(*) FROM albums a WHERE `+filter, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count albums: %w", err)
	}

	return total, nil
}

// sourceTracks returns indexed tracks as the catalog's tracks, each with its file path as its
// ref and the ref of the album it is grouped under.
//
// Parameters:
//   - tracks: the indexed tracks.
//
// Returns:
//   - []catalog.Track: the tracks, in the same order.
func (c *Catalog) sourceTracks(tracks []local.Track) []catalog.Track {
	out := make([]catalog.Track, 0, len(tracks))

	for i := range tracks {
		track := &tracks[i]

		out = append(out, catalog.Track{
			Source:    c.key,
			Ref:       track.Path,
			Title:     track.Title,
			Artist:    track.Artist,
			ArtistRef: track.ArtistRef(),
			Album:     track.Album,
			AlbumRef:  track.AlbumRef(),
			Genre:     track.Genre,
			Format:    track.Format(),
			Gain:      track.Gain,
			Year:      track.Year,
			Disc:      track.DiscNo,
			Number:    track.TrackNo,
			Duration:  track.Duration,
		})
	}

	return out
}

// albumFilter returns the condition that selects the albums of an album listing: an artist's, a
// genre's, a decade's, or every album.
//
// Parameters:
//   - query: the listing, whose artist, genre and decade the condition keeps to where they are set.
//
// Returns:
//   - string: the condition on the albums table, aliased a.
//   - []any: the arguments of the condition.
func albumFilter(query *catalog.AlbumQuery) (string, []any) {
	filter, args := "a.album != ''", []any{}

	if query.Artist != "" {
		filter, args = filter+" AND a.who = ?", append(args, query.Artist)
	}

	if query.Genre != "" {
		filter, args = filter+" AND a.genre = ?", append(args, query.Genre)
	}

	if query.Decade != 0 {
		filter += " AND a.year >= ? AND a.year < ?"

		args = append(args, query.Decade, query.Decade+catalog.DecadeYears)
	}

	return filter, args
}

// albumSorts returns the album orders [Catalog.Albums] supports, in menu order: recently
// added, name, artist and year. The index keeps no play counts, so [catalog.SortPlays] is not
// among them. Neither is [catalog.SortRandom].
//
// Returns:
//   - []catalog.AlbumSort: the orders, in a new slice.
func albumSorts() []catalog.AlbumSort {
	return []catalog.AlbumSort{catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear}
}

// albumOrderBy returns the ORDER BY terms that list albums in sort, grouped by the artist they
// are filed under, aliased who, and their title.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - string: the terms.
//   - error: [catalog.ErrUnsupportedSort] for an order the catalog does not support.
func albumOrderBy(sort catalog.AlbumSort) (string, error) {
	switch sort {
	case catalog.SortAdded:
		return addedOrder, nil
	case catalog.SortName:
		return nameOrder, nil
	case catalog.SortArtist:
		return artistOrder, nil
	case catalog.SortYear:
		return yearOrder, nil
	default:
		return "", fmt.Errorf("%w: local files have no %s order", catalog.ErrUnsupportedSort, sort)
	}
}
