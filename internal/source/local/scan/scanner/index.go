// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// refreshedSaves are the statements that record what was read of unchanged files, in one
// transaction.
type refreshedSaves struct {
	// formats records a file's format and marks it probed.
	formats *sql.Stmt
	// tags records a file's gain data and sort names, marks them read, and returns the file's
	// names.
	tags *sql.Stmt
	// keys records the keys a file's names sort under.
	keys *sql.Stmt
	// articles are the articles a name sorts without.
	articles catalog.Articles
}

// save records what was read of one unchanged file.
//
// Parameters:
//   - ctx: bounds the statements.
//   - file: the file, with what was read of it.
//
// Returns:
//   - error: the write failure.
func (r *refreshedSaves) save(ctx context.Context, file *outcome) error {
	track := &file.track

	if file.refresh.header {
		_, err := r.formats.ExecContext(ctx, nullText(track.StreamCodec), nullCount(track.BitDepth),
			nullCount(track.SampleRate), []byte(track.Path))
		if err != nil {
			return fmt.Errorf("save %s: %w", track.Path, err)
		}
	}

	if !file.refresh.tags {
		return nil
	}

	sorts := &track.SortNames
	args := append(gainArgs(&track.Gain), sorts.Title, sorts.Artist, sorts.Album, sorts.AlbumArtist, []byte(track.Path))

	var title, artist, album, albumArtist string

	err := r.tags.QueryRowContext(ctx, args...).Scan(&title, &artist, &album, &albumArtist)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err == nil {
		keys := sortKeys(r.articles, title, artist, album, albumArtist, sorts)

		_, err = r.keys.ExecContext(ctx, keys[0], keys[1], keys[2], keys[3], []byte(track.Path))
	}

	if err != nil {
		return fmt.Errorf("save %s: %w", track.Path, err)
	}

	return nil
}

// upsert inserts or updates tracks in one transaction. Every track was read whole, with the header
// and the tags included, so each is recorded as probed and with its loudness and sort tags read.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - tracks: the tracks.
//
// Returns:
//   - error: the write failure.
func (s *Scanner) upsert(ctx context.Context, tracks []local.Track) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		articles := s.articles()

		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO tracks (root, path, size, mtime, codec, title, artist, album,
				album_artist, genre, track_no, disc_no, year, duration_ms, stream_codec,
				bit_depth, sample_rate, probed, track_gain, track_peak, album_gain, album_peak,
				title_sort, artist_sort, album_sort, album_artist_sort, title_key, artist_key,
				album_key, album_artist_key, tags_read)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
				?, ?, 1)
			ON CONFLICT (path) DO UPDATE SET
				root = excluded.root, size = excluded.size, mtime = excluded.mtime,
				codec = excluded.codec, title = excluded.title, artist = excluded.artist,
				album = excluded.album, album_artist = excluded.album_artist,
				genre = excluded.genre, track_no = excluded.track_no,
				disc_no = excluded.disc_no, year = excluded.year,
				duration_ms = excluded.duration_ms, stream_codec = excluded.stream_codec,
				bit_depth = excluded.bit_depth, sample_rate = excluded.sample_rate,
				probed = excluded.probed, track_gain = excluded.track_gain,
				track_peak = excluded.track_peak, album_gain = excluded.album_gain,
				album_peak = excluded.album_peak, title_sort = excluded.title_sort,
				artist_sort = excluded.artist_sort, album_sort = excluded.album_sort,
				album_artist_sort = excluded.album_artist_sort, title_key = excluded.title_key,
				artist_key = excluded.artist_key, album_key = excluded.album_key,
				album_artist_key = excluded.album_artist_key, tags_read = excluded.tags_read`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer stmt.Close()

		for i := range tracks {
			_, err = stmt.ExecContext(ctx, trackArgs(&tracks[i], articles)...)
			if err != nil {
				return fmt.Errorf("save %s: %w", tracks[i].Path, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("save tracks: %w", err)
	}

	return nil
}

// saveRefreshed records what was read of unchanged files, in one transaction.
//
// It records the format of each file whose header was read, which marks the file as probed. It
// records the gain data and sort names of each file whose loudness and sort tags were read and the
// keys its names sort under, which marks the tags read. The other tags stay as they are.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - files: the files. Each has its path and what was read of it.
//
// Returns:
//   - error: the write failure.
func (s *Scanner) saveRefreshed(ctx context.Context, files []outcome) error {
	saves := refreshedSaves{formats: nil, tags: nil, keys: nil, articles: nil}

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		var err error

		saves.articles = s.articles()

		saves.formats, err = tx.PrepareContext(ctx, `
			UPDATE tracks SET stream_codec = ?, bit_depth = ?, sample_rate = ?, probed = 1
			WHERE path = ?`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer saves.formats.Close()

		saves.tags, err = tx.PrepareContext(ctx, `
			UPDATE tracks SET track_gain = ?, track_peak = ?, album_gain = ?, album_peak = ?,
				title_sort = ?, artist_sort = ?, album_sort = ?, album_artist_sort = ?, tags_read = 1
			WHERE path = ?
			RETURNING title, artist, album, album_artist`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer saves.tags.Close()

		saves.keys, err = tx.PrepareContext(ctx, `
			UPDATE tracks SET title_key = ?, artist_key = ?, album_key = ?, album_artist_key = ?
			WHERE path = ?`)
		if err != nil {
			return fmt.Errorf("prepare: %w", err)
		}

		defer saves.keys.Close()

		for i := range files {
			err = saves.save(ctx, &files[i])
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("save refreshed files: %w", err)
	}

	return nil
}

// prune removes the tracks of files a walk did not find.
//
// Parameters:
//   - ctx: bounds the transaction.
//   - gone: the paths of the tracks.
//
// Returns:
//   - int: how many tracks were removed.
//   - error: the write failure.
func (s *Scanner) prune(ctx context.Context, gone []string) (int, error) {
	if len(gone) == 0 {
		return 0, nil
	}

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		for _, path := range gone {
			_, err := tx.ExecContext(ctx, "DELETE FROM tracks WHERE path = ?", []byte(path))
			if err != nil {
				return fmt.Errorf("remove %s: %w", path, err)
			}
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("prune index: %w", err)
	}

	return len(gone), nil
}

// dropOtherRoots removes tracks under folders that are not in roots.
//
// Parameters:
//   - ctx: bounds the write.
//   - roots: the music folders.
//
// Returns:
//   - int: how many tracks were removed.
//   - error: the write failure.
func (s *Scanner) dropOtherRoots(ctx context.Context, roots []string) (int, error) {
	// A nil slice encodes as null, and NOT IN over json_each('null') matches nothing.
	if roots == nil {
		roots = []string{}
	}

	// A string slice always encodes, so Marshal cannot fail.
	list, _ := json.Marshal(roots)

	var removed int64

	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		removed, execErr = store.Affected(ctx, tx,
			"DELETE FROM tracks WHERE root NOT IN (SELECT value FROM json_each(?))",
			string(list))
		if execErr != nil {
			return fmt.Errorf("delete: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("remove old folders: %w", err)
	}

	return int(removed), nil
}

// nullText returns s for a nullable column, with an empty s as NULL.
//
// Parameters:
//   - s: the text.
//
// Returns:
//   - [sql.NullString]: s, valid when it is not empty.
func nullText(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// nullCount returns n for a nullable column, with an n that is not positive as NULL.
//
// Parameters:
//   - n: the count, such as a sample rate.
//
// Returns:
//   - [sql.NullInt64]: n, valid when it is positive.
func nullCount(n int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(n), Valid: n > 0}
}

// gainArgs returns gain data as the four nullable gain columns take it, in the order track gain,
// track peak, album gain, and album peak.
//
// Parameters:
//   - gain: the gain data.
//
// Returns:
//   - []any: a [sql.NullFloat64] for each column, NULL for a value not given.
func gainArgs(gain *audio.Gain) []any {
	return []any{
		sql.NullFloat64{Float64: gain.TrackGain, Valid: gain.TrackGainKnown},
		sql.NullFloat64{Float64: gain.TrackPeak, Valid: gain.TrackPeakKnown},
		sql.NullFloat64{Float64: gain.AlbumGain, Valid: gain.AlbumGainKnown},
		sql.NullFloat64{Float64: gain.AlbumPeak, Valid: gain.AlbumPeakKnown},
	}
}

// trackArgs returns the values a track's row takes in the upsert, in its column order. Those are
// the file and its tags, the format, the gain data, the sort tags, and then the keys its names sort
// under.
//
// Parameters:
//   - track: the track, read whole.
//   - articles: the articles names sort without.
//
// Returns:
//   - []any: the values.
func trackArgs(track *local.Track, articles catalog.Articles) []any {
	sorts := &track.SortNames

	args := append([]any{
		track.Root, []byte(track.Path), track.Size,
		track.ModTime.UnixNano(), track.Codec, track.Title, track.Artist, track.Album,
		track.AlbumArtist, track.Genre, track.TrackNo, track.DiscNo, track.Year,
		track.Duration.Milliseconds(), nullText(track.StreamCodec), nullCount(track.BitDepth),
		nullCount(track.SampleRate),
	}, gainArgs(&track.Gain)...)

	keys := sortKeys(articles, track.Title, track.Artist, track.Album, track.AlbumArtist, sorts)

	return append(args, sorts.Title, sorts.Artist, sorts.Album, sorts.AlbumArtist, keys[0], keys[1], keys[2], keys[3])
}

// sortKeys returns the keys a track's title, artist, album, and album artist sort under, in the
// order of their columns.
//
// Parameters:
//   - articles: the articles a name sorts without.
//   - title: the track's title.
//   - artist: the track's artist.
//   - album: the album's title.
//   - albumArtist: the album's artist.
//   - sorts: the track's sort names.
//
// Returns:
//   - [4]string: the four keys, in column order.
func sortKeys(articles catalog.Articles, title, artist, album, albumArtist string, sorts *catalog.SortNames) [4]string {
	return [4]string{
		articles.SortKey(title, sorts.Title), articles.SortKey(artist, sorts.Artist),
		articles.SortKey(album, sorts.Album), articles.SortKey(albumArtist, sorts.AlbumArtist),
	}
}
