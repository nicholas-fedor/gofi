// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// trackColumns lists the columns scanTrack reads, in order.
const trackColumns = `t.id, t.root, t.path, t.size, t.mtime, t.codec, t.title, t.artist,
	t.album, t.album_artist, t.genre, t.track_no, t.disc_no, t.year, t.duration_ms, t.source_id, t.ref`

// Search returns up to limit tracks matching every word of query, best matches first. Each
// word matches as a prefix, so partial words find results while typing.
func Search(ctx context.Context, db *store.Store, query string, limit int) ([]Track, error) {
	words := strings.Fields(query)
	if len(words) == 0 || limit <= 0 {
		return nil, nil
	}

	// The unicode61 tokenizer does not split CJK text into words, so match it as substrings.
	if hasCJK(query) {
		return likeSearch(ctx, db, words, limit)
	}

	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+`
		FROM tracks_fts f JOIN tracks t ON t.id = f.rowid
		WHERE tracks_fts MATCH ?
		ORDER BY bm25(tracks_fts) LIMIT ?`, ftsQuery(words), limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return collectTracks(rows)
}

// ftsQuery turns words into an FTS5 query that requires every word as a prefix. Each word is
// quoted, so FTS5 syntax in user input is matched literally.
func ftsQuery(words []string) string {
	terms := make([]string, 0, len(words))
	for _, w := range words {
		terms = append(terms, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`)
	}

	return strings.Join(terms, " ")
}

// likeSearch matches every word as a substring of the title, artist or album.
func likeSearch(ctx context.Context, db *store.Store, words []string, limit int) ([]Track, error) {
	clauses := make([]string, 0, len(words))
	args := make([]any, 0, len(words)*3+1)

	const clause = `(t.title LIKE ? ESCAPE '\' OR t.artist LIKE ? ESCAPE '\'
		OR t.album LIKE ? ESCAPE '\')`

	for _, w := range words {
		clauses = append(clauses, clause)

		pattern := "%" + escapeLike(w) + "%"

		args = append(args, pattern, pattern, pattern)
	}

	args = append(args, limit)

	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t
		WHERE `+strings.Join(clauses, " AND ")+`
		ORDER BY t.album_artist, t.album, t.disc_no, t.track_no LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return collectTracks(rows)
}

// escapeLike escapes LIKE wildcards with a backslash.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// hasCJK reports whether s contains Chinese, Japanese or Korean characters.
func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}

	return false
}

// collectTracks reads every row and closes rows.
func collectTracks(rows *sql.Rows) ([]Track, error) {
	defer rows.Close()

	var tracks []Track

	for rows.Next() {
		var (
			track    Track
			path     []byte
			mtime    int64
			duration int64
		)

		err := rows.Scan(
			&track.ID,
			&track.Root,
			&path,
			&track.Size,
			&mtime,
			&track.Codec,
			&track.Title,
			&track.Artist,
			&track.Album,
			&track.AlbumArtist,
			&track.Genre,
			&track.TrackNo,
			&track.DiscNo,
			&track.Year,
			&duration,
			&track.SourceID,
			&track.Ref,
		)
		if err != nil {
			return nil, fmt.Errorf("read track: %w", err)
		}

		track.Path = string(path)
		track.ModTime = time.Unix(0, mtime)
		track.Duration = time.Duration(duration) * time.Millisecond
		tracks = append(tracks, track)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read track: %w", err)
	}

	return tracks, nil
}
