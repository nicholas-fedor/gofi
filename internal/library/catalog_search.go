// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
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
	// tracks selects the [trackColumns] of the best matching local tracks, best first.
	tracks string
	// artistArgs, albumArgs and trackArgs are the arguments of artists, albums and tracks.
	artistArgs, albumArgs, trackArgs []any
}

const (
	// ftsArtists selects for [finder.artists] through the full-text index. An artist's name is
	// the album artist, or the track artist on tracks without one, so each half of the union
	// matches the column that names the artist.
	ftsArtists = `
		SELECT t.album_artist AS who, t.album AS album FROM tracks t
		WHERE t.source_id = 0 AND t.album_artist != ''
			AND t.id IN (SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ?)
		UNION ALL
		SELECT t.artist, t.album FROM tracks t
		WHERE t.source_id = 0 AND t.album_artist = ''
			AND t.id IN (SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ?)`
	// ftsAlbums defines [finder.albums] through the full-text index. The matches table is
	// materialized because bm25 does not work inside an aggregate. An album title match weighs
	// ten times as much as an artist match, so albums named for the query come before albums by
	// an artist named for it.
	ftsAlbums = `
		matches AS MATERIALIZED (
			SELECT ` + albumArtist + ` AS who, t.album AS album,
				bm25(tracks_fts, 1, 1, 10, 1, 1) AS score
			FROM tracks_fts f JOIN tracks t ON t.id = f.rowid
			WHERE tracks_fts MATCH ? AND t.source_id = 0 AND t.album != ''
		),
		hits AS (
			SELECT who, album, MIN(score) AS score FROM matches
			GROUP BY who, album
			ORDER BY score, who COLLATE NOCASE, album COLLATE NOCASE, who, album
			LIMIT ?
		)`
	// ftsTracks selects for [finder.tracks] through the full-text index. A title match weighs
	// ten times as much as a match in another tag, so tracks named for the query come first.
	ftsTracks = `
		SELECT ` + trackColumns + `
		FROM tracks_fts f JOIN tracks t ON t.id = f.rowid
		WHERE tracks_fts MATCH ? AND t.source_id = 0
		ORDER BY bm25(tracks_fts, 10, 1, 1, 1, 1), t.path
		LIMIT ?`
)

// Search returns up to limit each of the local artists, albums and tracks that match every
// word of query, best matches first. Each word matches as a prefix, ignoring case and
// diacritics, so partial words find results while typing. Chinese, Japanese and Korean text
// matches as substrings instead, because the full-text index does not split it into words.
//
// An artist matches by name and comes with its album count, the artists with the most albums
// first. Artists without albums are left out, because their album listing would be empty. An
// album matches by its title and artists, and its counts cover all of its tracks. A track
// matches by any of its tags.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the words to match.
//   - limit: the most results of each kind.
//
// Returns:
//   - sources.Results: the matches, or none for a blank query or a limit below 1.
//   - error: the query failure.
func (c *Catalog) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	words := strings.Fields(query)
	if len(words) == 0 || limit < 1 {
		return sources.Results{}, nil
	}

	var find finder

	// The unicode61 tokenizer does not split CJK text into words, so match it as substrings.
	if hasCJK(query) {
		find = likeFinder(words, limit)
	} else {
		find = ftsFinder(words, limit)
	}

	artists, err := c.searchArtists(ctx, &find)
	if err != nil {
		return sources.Results{}, err
	}

	albums, err := c.searchAlbums(ctx, &find)
	if err != nil {
		return sources.Results{}, err
	}

	tracks, err := c.searchTracks(ctx, &find)
	if err != nil {
		return sources.Results{}, err
	}

	return sources.Results{Artists: artists, Albums: albums, Tracks: tracks}, nil
}

// searchAlbums returns the albums that match a search, best first. Their track counts, lengths
// and years cover all of their local tracks, not only the ones that match.
//
// Parameters:
//   - ctx: bounds the query.
//   - find: the search.
//
// Returns:
//   - []sources.Album: the albums.
//   - error: the query failure.
func (c *Catalog) searchAlbums(ctx context.Context, find *finder) ([]sources.Album, error) {
	// The join tests the artist as [byArtist] does, so it reads each album through the album
	// index.
	rows, err := c.db.Read().QueryContext(ctx, `
		WITH `+find.albums+`
		SELECT h.who, h.album, MAX(t.year), COUNT(*), SUM(t.duration_ms)
		FROM hits h JOIN tracks t
			ON t.album = h.album AND t.album_artist IN (h.who, '') AND `+albumArtist+` = h.who
		WHERE +t.source_id = 0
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
//   - []sources.Artist: the artists, each with its album count.
//   - error: the query failure.
func (c *Catalog) searchArtists(ctx context.Context, find *finder) ([]sources.Artist, error) {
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

	defer rows.Close()

	var (
		artists []sources.Artist
		name    string
		albums  int
	)

	for rows.Next() {
		err = rows.Scan(&name, &albums)
		if err != nil {
			return nil, fmt.Errorf("search artists: %w", err)
		}

		artists = append(artists, sources.Artist{Source: c.key, Ref: name, Name: name, Albums: albums})
	}

	err = rows.Err()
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
//   - []sources.Track: the tracks.
//   - error: the query failure.
func (c *Catalog) searchTracks(ctx context.Context, find *finder) ([]sources.Track, error) {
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
// full-text index does not split into words. It matches the same tags as [ftsFinder].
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
			WHERE t.source_id = 0 AND ` + artistMatch,
		albums: `
			hits AS (
				SELECT ` + albumArtist + ` AS who, t.album AS album, 0 AS score FROM tracks t
				WHERE t.source_id = 0 AND t.album != '' AND ` + albumMatch + `
				GROUP BY who, t.album
				ORDER BY ` + albumOrder + `
				LIMIT ?
			)`,
		tracks: `
			SELECT ` + trackColumns + ` FROM tracks t
			WHERE t.source_id = 0 AND ` + trackMatch + `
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
//   - query: the query, from [ftsQuery].
//
// Returns:
//   - string: the restricted query.
func ftsColumns(columns, query string) string {
	return columns + " : (" + query + ")"
}
