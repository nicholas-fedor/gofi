// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// trackColumns lists the columns of a track row, in the order they are read into a [local.Track]. A
// format column the header did not give reads as an empty string or 0, and a gain column the tags
// did not give as NULL.
const trackColumns = `t.id, t.root, t.path, t.size, t.mtime, t.codec, t.title, t.artist,
	t.album, t.album_artist, t.filed_artist, t.genre, t.track_no, t.disc_no, t.year, t.duration_ms,
	COALESCE(t.stream_codec, ''), COALESCE(t.bit_depth, 0), COALESCE(t.sample_rate, 0),
	t.track_gain, t.track_peak, t.album_gain, t.album_peak`

// Search returns up to limit tracks matching every word of query, best matches first. Each word
// matches as a prefix, so partial words find results while typing.
//
// Parameters:
//   - ctx: bounds the read.
//   - db: the database.
//   - query: the words to find.
//   - limit: the most tracks to return.
//
// Returns:
//   - []local.Track: the tracks, or none for a query without words.
//   - error: the read failure.
func Search(ctx context.Context, db *store.Store, query string, limit int) ([]local.Track, error) {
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

// ftsQuery turns words into an FTS5 query that requires every word as a prefix, with each word
// quoted. That makes FTS5 match any of its own syntax in the user's input as plain text. FTS5 ends a
// query at a NUL character. Each one becomes a space.
//
// Parameters:
//   - words: the words of the query.
//
// Returns:
//   - string: the FTS5 query.
func ftsQuery(words []string) string {
	quoted := strings.NewReplacer(`"`, `""`, "\x00", " ")

	terms := make([]string, 0, len(words))
	for _, w := range words {
		terms = append(terms, `"`+quoted.Replace(w)+`"*`)
	}

	return strings.Join(terms, " ")
}

// likeSearch matches every word as a substring of the title, artist, or album.
//
// Parameters:
//   - ctx: bounds the read.
//   - db: the database.
//   - words: the words to find.
//   - limit: the most tracks to return.
//
// Returns:
//   - []local.Track: the tracks, by the artist they are filed under, album, and place on the album.
//   - error: the read failure.
func likeSearch(ctx context.Context, db *store.Store, words []string, limit int) ([]local.Track, error) {
	match, args := likeMatch(words, "t.title", "t.artist", "t.album")

	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t
		WHERE `+match+`
		ORDER BY t.who, t.album, t.disc_no, t.track_no LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return collectTracks(rows)
}

// likeMatch builds a condition that is true when every word is a substring of at least one of
// the columns. LIKE wildcards in the words are escaped and match as plain characters.
//
// Parameters:
//   - words: the words that must all match.
//   - columns: the SQL expressions a word may match.
//
// Returns:
//   - string: the condition, with a placeholder for each word in each column.
//   - []any: the patterns for the placeholders, in order.
func likeMatch(words []string, columns ...string) (string, []any) {
	tests := make([]string, 0, len(columns))
	for _, column := range columns {
		tests = append(tests, column+` LIKE ? ESCAPE '\'`)
	}

	clause := "(" + strings.Join(tests, " OR ") + ")"
	clauses := make([]string, 0, len(words))
	args := make([]any, 0, len(words)*len(columns))

	for _, word := range words {
		pattern := "%" + escapeLike(word) + "%"

		clauses = append(clauses, clause)
		for range columns {
			args = append(args, pattern)
		}
	}

	return strings.Join(clauses, " AND "), args
}

// escapeLike escapes LIKE wildcards with a backslash.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - string: the escaped text, for a LIKE whose escape character is the backslash.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// hasCJK reports whether s contains Chinese, Japanese, or Korean characters.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - bool: whether it contains one.
func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}

	return false
}

// collectTracks reads every row and closes the result set. Each row has the columns of a track row,
// from the track's ID to its album peak.
//
// Parameters:
//   - rows: the result set.
//
// Returns:
//   - []local.Track: the tracks, in row order.
//   - error: the read failure.
func collectTracks(rows *sql.Rows) ([]local.Track, error) {
	defer rows.Close()

	var (
		tracks   []local.Track
		track    local.Track
		path     []byte
		mtime    int64
		duration int64
		gain     [4]sql.NullFloat64
	)

	dest := []any{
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
		&track.FiledArtist,
		&track.Genre,
		&track.TrackNo,
		&track.DiscNo,
		&track.Year,
		&duration,
		&track.StreamCodec,
		&track.BitDepth,
		&track.SampleRate,
		&gain[0],
		&gain[1],
		&gain[2],
		&gain[3],
	}

	for rows.Next() {
		err := rows.Scan(dest...)
		if err != nil {
			return nil, fmt.Errorf("read track: %w", err)
		}

		track.Path = string(path)
		track.ModTime = time.Unix(0, mtime)
		track.Duration = time.Duration(duration) * time.Millisecond
		track.Gain = store.GainOf(gain)
		tracks = append(tracks, track)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read track: %w", err)
	}

	return tracks, nil
}
