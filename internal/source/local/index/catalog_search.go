// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// finder holds the queries that find the local matches of one search, one for each kind of
// result. Each argument list ends with the most results of its kind, for the last placeholder
// of its query.
type finder struct {
	// artists selects the artist, as who, and the album of every local track filed under an
	// artist whose name matches.
	artists string
	// albums defines the hits table of the best matching local albums, with the columns who,
	// album and score. A lower score is a better match.
	albums string
	// tracks selects the track row columns of the best matching local tracks, best first.
	tracks string
	// artistArgs, albumArgs and trackArgs are the arguments of artists, albums and tracks.
	artistArgs, albumArgs, trackArgs []any
}

const (
	// ftsArtists selects through the full-text index the artist, as who, and the album of every
	// local track filed under an artist whose name matches. An artist's name is the album artist,
	// or the track artist on tracks without one. The first half of the union matches the album
	// artist column, and the second half matches the track artist column.
	ftsArtists = `
		SELECT t.album_artist AS who, t.album AS album FROM tracks t
		WHERE t.album_artist != ''
			AND t.id IN (SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ?)
		UNION ALL
		SELECT t.artist, t.album FROM tracks t
		WHERE t.album_artist = ''
			AND t.id IN (SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ?)`
	// ftsAlbums defines through the full-text index the hits table of the best matching local
	// albums, with the columns who, album and score. The matches table is materialized because
	// bm25 does not work in a query that groups its rows. A match in an album's title weighs ten
	// times as much as a match in an artist. Albums named for the query then come before albums by
	// an artist named for it.
	ftsAlbums = `
		matches AS MATERIALIZED (
			SELECT ` + albumArtist + ` AS who, t.album AS album,
				bm25(tracks_fts, 1, 1, 10, 1, 1) AS score
			FROM tracks_fts f JOIN tracks t ON t.id = f.rowid
			WHERE tracks_fts MATCH ? AND t.album != ''
		),
		hits AS (
			SELECT who, album, MIN(score) AS score FROM matches
			GROUP BY who, album
			ORDER BY score, who COLLATE NOCASE, album COLLATE NOCASE, who, album
			LIMIT ?
		)`
	// ftsTracks selects the track row columns of the best matching local tracks through the
	// full-text index, best first. A title match weighs ten times as much as a match in another
	// tag, so tracks named for the query come first.
	ftsTracks = `
		SELECT ` + trackColumns + `
		FROM tracks_fts f JOIN tracks t ON t.id = f.rowid
		WHERE tracks_fts MATCH ?
		ORDER BY bm25(tracks_fts, 10, 1, 1, 1, 1), t.path
		LIMIT ?`
)

// searchAll returns up to limit each of the local artists, albums and tracks that match every
// word of query, best matches first. Each word matches as a prefix, ignoring case and
// diacritics, so partial words find results while typing. Chinese, Japanese and Korean text
// matches as substrings instead, because the full-text index does not split it into words.
//
// An artist matches by name and comes with its album count, the artists with the most albums
// first. Artists without albums are left out, because their album listing would be empty. An
// album matches by its title and artists, and its counts are those of the whole album. A track
// matches by any of its tags.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the words to match.
//   - limit: the most results of each kind.
//
// Returns:
//   - catalog.Results: the matches, or none for a blank query or a limit below 1.
//   - error: the query failure.
func (c *Catalog) searchAll(ctx context.Context, query string, limit int) (catalog.Results, error) {
	find, ok := finderFor(query, limit)
	if !ok {
		return catalog.Results{}, nil
	}

	artists, err := c.searchArtists(ctx, &find)
	if err != nil {
		return catalog.Results{}, err
	}

	albums, err := c.searchAlbums(ctx, &find)
	if err != nil {
		return catalog.Results{}, err
	}

	tracks, err := c.searchTracks(ctx, &find)
	if err != nil {
		return catalog.Results{}, err
	}

	return catalog.Results{Artists: artists, Albums: albums, Tracks: tracks, Playlists: nil}, nil
}

// Search returns up to limit of the local matches of each kind for query. A search of one kind
// finds that kind's matches alone, as a search of every kind finds them, through the one query
// that kind takes.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the words to match.
//   - kind: the kind of match to return, or [catalog.KindAll] for every kind.
//   - limit: the most results of each kind.
//
// Returns:
//   - catalog.Results: the matches of kind, or none for a blank query or a limit below 1.
//   - error: the query failure.
func (c *Catalog) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	find, ok := finderFor(query, limit)
	if !ok {
		return catalog.Results{}, nil
	}

	var (
		found catalog.Results
		err   error
	)

	switch kind {
	case catalog.KindArtists:
		found.Artists, err = c.searchArtists(ctx, &find)
	case catalog.KindAlbums:
		found.Albums, err = c.searchAlbums(ctx, &find)
	case catalog.KindTracks:
		found.Tracks, err = c.searchTracks(ctx, &find)
	case catalog.KindAll:
		return c.searchAll(ctx, query, limit)
	default:
		return c.searchAll(ctx, query, limit)
	}

	if err != nil {
		return catalog.Results{}, err
	}

	return found, nil
}

// searchAlbums returns the albums that match a search, best first. Each album's track count,
// length, year, genre and added time are those of the whole album, including the local tracks that
// do not match.
//
// Parameters:
//   - ctx: bounds the query.
//   - find: the search.
//
// Returns:
//   - []catalog.Album: the albums.
//   - error: the query failure.
func (c *Catalog) searchAlbums(ctx context.Context, find *finder) ([]catalog.Album, error) {
	// The join tests the artist with an IN test, as an album's track listing does, so it reads
	// each album through the album index.
	rows, err := c.db.Read().QueryContext(ctx, `
		WITH `+find.albums+`
		SELECT h.who, h.album, `+albumTotals+`
		FROM hits h JOIN tracks t
			ON t.album = h.album AND t.album_artist IN (h.who, '') AND `+albumArtist+` = h.who
		GROUP BY h.who, h.album
		ORDER BY MIN(h.score), h.who COLLATE NOCASE, h.album COLLATE NOCASE, h.who, h.album`,
		find.albumArgs...)
	if err != nil {
		return nil, fmt.Errorf("search albums: %w", err)
	}

	albums, err := c.collectAlbums(rows)
	if err != nil {
		return nil, fmt.Errorf("search albums: %w", err)
	}

	return albums, nil
}

// searchArtists returns the artists that match a search, the ones with the most albums first.
//
// Parameters:
//   - ctx: bounds the query.
//   - find: the search.
//
// Returns:
//   - []catalog.Artist: the artists, each with its album count.
//   - error: the query failure.
func (c *Catalog) searchArtists(ctx context.Context, find *finder) ([]catalog.Artist, error) {
	rows, err := c.db.Read().QueryContext(ctx, `
		SELECT who, COUNT(DISTINCT NULLIF(album, '')) AS albums
		FROM (`+find.artists+`)
		GROUP BY who
		HAVING albums > 0
		ORDER BY albums DESC, COUNT(*) DESC, who COLLATE NOCASE, who
		LIMIT ?`, find.artistArgs...)
	if err != nil {
		return nil, fmt.Errorf("search artists: %w", err)
	}

	artists, err := c.collectArtists(rows)
	if err != nil {
		return nil, fmt.Errorf("search artists: %w", err)
	}

	return artists, nil
}

// searchTracks returns the tracks that match a search, best first.
//
// Parameters:
//   - ctx: bounds the query.
//   - find: the search.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the query failure.
func (c *Catalog) searchTracks(ctx context.Context, find *finder) ([]catalog.Track, error) {
	rows, err := c.db.Read().QueryContext(ctx, find.tracks, find.trackArgs...)
	if err != nil {
		return nil, fmt.Errorf("search tracks: %w", err)
	}

	tracks, err := collectTracks(rows)
	if err != nil {
		return nil, fmt.Errorf("search tracks: %w", err)
	}

	return c.sourceTracks(tracks), nil
}

// finderFor returns the search for query. It matches every word as a prefix through the
// full-text index. Chinese, Japanese and Korean text matches as a substring instead, since the
// index's unicode61 tokenizer does not split it into words.
//
// Parameters:
//   - query: the words to match.
//   - limit: the most results of each kind.
//
// Returns:
//   - finder: the search.
//   - bool: false for a blank query or a limit below 1, which finds nothing.
func finderFor(query string, limit int) (finder, bool) {
	words := strings.Fields(query)
	if len(words) == 0 || limit < 1 {
		return finder{}, false
	}

	if hasCJK(query) {
		return likeFinder(words, limit), true
	}

	return ftsFinder(words, limit), true
}

// ftsFinder returns the search that matches every word as a prefix through the full-text
// index.
//
// Parameters:
//   - words: the words that must all match.
//   - limit: the most results of each kind.
//
// Returns:
//   - finder: the search.
func ftsFinder(words []string, limit int) finder {
	terms := ftsQuery(words)

	return finder{
		artists:    ftsArtists,
		albums:     ftsAlbums,
		tracks:     ftsTracks,
		artistArgs: []any{ftsColumns("album_artist", terms), ftsColumns("artist", terms), limit},
		albumArgs:  []any{ftsColumns("{album album_artist artist}", terms), limit},
		trackArgs:  []any{terms, limit},
	}
}

// likeFinder returns the search that matches every word as a substring, for text the
// full-text index does not split into words. It matches the same tags as the full-text search.
//
// Parameters:
//   - words: the words that must all match.
//   - limit: the most results of each kind.
//
// Returns:
//   - finder: the search.
func likeFinder(words []string, limit int) finder {
	artistMatch, artistArgs := likeMatch(words, albumArtist)
	albumMatch, albumArgs := likeMatch(words, "t.album", "t.album_artist", "t.artist")
	trackMatch, trackArgs := likeMatch(words, "t.title", "t.artist", "t.album", "t.album_artist", "t.genre")

	return finder{
		artists: `
			SELECT ` + albumArtist + ` AS who, t.album AS album FROM tracks t
			WHERE ` + artistMatch,
		albums: `
			hits AS (
				SELECT ` + albumArtist + ` AS who, t.album AS album, 0 AS score FROM tracks t
				WHERE t.album != '' AND ` + albumMatch + `
				GROUP BY who, t.album
				ORDER BY ` + albumOrder + `
				LIMIT ?
			)`,
		tracks: `
			SELECT ` + trackColumns + ` FROM tracks t
			WHERE ` + trackMatch + `
			ORDER BY ` + albumArtist + ` COLLATE NOCASE, t.album COLLATE NOCASE, t.disc_no,
				t.track_no, t.path
			LIMIT ?`,
		artistArgs: append(artistArgs, limit),
		albumArgs:  append(albumArgs, limit),
		trackArgs:  append(trackArgs, limit),
	}
}

// ftsColumns restricts an FTS5 query to some of the index's columns.
//
// Parameters:
//   - columns: a column name, or a braced list of names such as {album artist}.
//   - query: the FTS5 query, which requires every word as a prefix.
//
// Returns:
//   - string: the restricted query.
func ftsColumns(columns, query string) string {
	return columns + " : (" + query + ")"
}
