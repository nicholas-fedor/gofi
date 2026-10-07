// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Album is a group of tracks sharing an album artist and album name.
type Album struct {
	// Added is when the newest of its files changed, which orders "recently added".
	Added  time.Time
	Artist string
	Title  string
	// Source names the source the album comes from, such as "local".
	Source   string
	Year     int
	Tracks   int
	Duration time.Duration
}

// Artist is an album artist, or a track artist for tracks without one.
type Artist struct {
	Name   string
	Albums int
	Tracks int
}

// localSource names the source of every album in the local index.
const localSource = "local"

// albumArtist groups a track under its album artist, or its artist when that is not set.
const albumArtist = "CASE WHEN t.album_artist != '' THEN t.album_artist ELSE t.artist END"

// ErrNoTrack is returned by [TrackAt] for a path the index does not hold.
var ErrNoTrack = errors.New("track not in the library")

// Albums returns every album, most recently added first.
func Albums(ctx context.Context, db *store.Store) ([]Album, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+albumArtist+` AS who, t.album, MAX(t.year), COUNT(*), SUM(t.duration_ms),
			MAX(t.mtime)
		FROM tracks t WHERE t.album != ''
		GROUP BY who, t.album
		ORDER BY MAX(t.mtime) DESC, who COLLATE NOCASE, t.album COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list albums: %w", err)
	}

	defer rows.Close()

	var albums []Album

	for rows.Next() {
		var (
			album      Album
			durationMS int64
			added      int64
		)

		err = rows.Scan(&album.Artist, &album.Title, &album.Year, &album.Tracks, &durationMS,
			&added)
		if err != nil {
			return nil, fmt.Errorf("list albums: %w", err)
		}

		album.Duration = time.Duration(durationMS) * time.Millisecond
		album.Added = time.Unix(0, added)
		album.Source = localSource
		albums = append(albums, album)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list albums: %w", err)
	}

	return albums, nil
}

// Artists returns every artist in name order, with album and track counts.
func Artists(ctx context.Context, db *store.Store) ([]Artist, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+albumArtist+` AS who, COUNT(DISTINCT NULLIF(t.album, '')), COUNT(*)
		FROM tracks t
		GROUP BY who
		ORDER BY who COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list artists: %w", err)
	}

	defer rows.Close()

	var artists []Artist

	for rows.Next() {
		var artist Artist

		err = rows.Scan(&artist.Name, &artist.Albums, &artist.Tracks)
		if err != nil {
			return nil, fmt.Errorf("list artists: %w", err)
		}

		artists = append(artists, artist)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list artists: %w", err)
	}

	return artists, nil
}

// Tracks returns every track, by artist, album, disc and track number.
func Tracks(ctx context.Context, db *store.Store) ([]Track, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t
		ORDER BY `+albumArtist+` COLLATE NOCASE, t.album COLLATE NOCASE, t.disc_no, t.track_no,
			t.title COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}

	return collectTracks(rows)
}

// AlbumTracks returns the tracks of one album in disc and track order.
func AlbumTracks(ctx context.Context, db *store.Store, artist, album string) ([]Track, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t
		WHERE `+albumArtist+` = ? AND t.album = ?
		ORDER BY t.disc_no, t.track_no, t.title COLLATE NOCASE`, artist, album)
	if err != nil {
		return nil, fmt.Errorf("list album tracks: %w", err)
	}

	return collectTracks(rows)
}

// TrackAt returns the indexed track at path.
func TrackAt(ctx context.Context, db *store.Store, path string) (Track, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t WHERE t.path = ?`, []byte(path))
	if err != nil {
		return Track{}, fmt.Errorf("find track: %w", err)
	}

	tracks, err := collectTracks(rows)
	if err != nil {
		return Track{}, err
	}

	if len(tracks) == 0 {
		return Track{}, fmt.Errorf("%w: %s", ErrNoTrack, path)
	}

	return tracks[0], nil
}
