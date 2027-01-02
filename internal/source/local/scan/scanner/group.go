// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// credit is an artist and the key the artist sorts under.
type credit struct {
	name string
	key  string
}

// folderAlbum identifies the files in one folder that share an album title.
type folderAlbum struct {
	folder string
	title  string
}

// untagged is a track whose file has no album artist tag.
type untagged struct {
	// artist is the track's own artist.
	artist credit
	// filed is the artist the index files the track under in place of its own, or empty.
	filed credit
	// id is the track's row.
	id int64
}

// albumGroup is what decides the artist an album's untagged files are filed under.
type albumGroup struct {
	// tags are the keys of the album artists the album's other files name, by name.
	tags map[string]string
	// tracks are the files without an album artist.
	tracks []untagged
}

// variousArtists is the artist a compilation is filed under.
const variousArtists = "Various Artists"

// artist returns the artist the group's untagged files are filed under.
//
// The one album artist the other files name comes first. The next choice is the one artist the
// files have, or the one every other artist starts with, as "ATB & Topic" starts with "ATB". An
// album with none of those is a compilation.
//
// Parameters:
//   - articles: the articles a name sorts without.
//
// Returns:
//   - credit: the artist, or empty to file each track under its own.
func (g *albumGroup) artist(articles catalog.Articles) credit {
	if len(g.tags) > 1 {
		return credit{}
	}

	for name, key := range g.tags {
		return credit{name: name, key: key}
	}

	lead := g.shortest()

	for i := range g.tracks {
		name := g.tracks[i].artist.name
		if name != "" && !leads(lead.name, name) {
			return credit{name: variousArtists, key: articles.SortKey(variousArtists, "")}
		}
	}

	return lead
}

// shortest returns the shortest artist of the group's untagged files, which is the only one that
// every other can start with.
//
// Returns:
//   - credit: the artist with the least of its keys, or empty when no file has an artist.
func (g *albumGroup) shortest() credit {
	var short credit

	for i := range g.tracks {
		artist := g.tracks[i].artist
		if artist.name == "" {
			continue
		}

		shorter := short.name == "" || len(artist.name) < len(short.name)
		if shorter || artist.name == short.name && artist.key < short.key {
			short = artist
		}
	}

	return short
}

// regroup files the tracks without an album artist under the artist their folder gives them, and
// writes the tracks whose artist changes.
//
// It includes the folders at or under dir where the scan read no file. A failed scan can leave the
// albums of those apart.
//
// Parameters:
//   - ctx: bounds the write.
//   - dir: the folder's path.
//
// Returns:
//   - error: the read or write failure.
func (s *Scanner) regroup(ctx context.Context, dir string) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := regroupTracks(ctx, tx, dir, s.articles())

		return err
	})
	if err != nil {
		return fmt.Errorf("group albums: %w", err)
	}

	return nil
}

// folder returns the folder whose albums a scan of the tree can change. That is the tree's start,
// or the folder that holds it when the start is a file or is gone.
//
// Returns:
//   - string: the folder's path.
func (t *tree) folder() string {
	start := t.start

	info, err := t.dir.Stat(filepath.FromSlash(start))
	if err != nil || !info.IsDir() {
		start = path.Dir(start)
	}

	return filepath.Join(t.root, filepath.FromSlash(start))
}

// regroupTracks files the tracks without an album artist at or under dir and writes the ones whose
// artist changes.
//
// Parameters:
//   - ctx: bounds the reads and writes.
//   - tx: the write.
//   - dir: the folder's path, or "" for every track.
//   - articles: the articles a name sorts without.
//
// Returns:
//   - int: how many tracks are filed under another artist or key than before.
//   - error: the read or write failure.
func regroupTracks(ctx context.Context, tx *sql.Tx, dir string, articles catalog.Articles) (int, error) {
	groups, err := untaggedGroups(ctx, tx, dir)
	if err != nil || len(groups) == 0 {
		return 0, err
	}

	err = addTags(ctx, tx, dir, groups)
	if err != nil {
		return 0, err
	}

	update, err := tx.PrepareContext(ctx, "UPDATE tracks SET filed_artist = ?, filed_artist_key = ? WHERE id = ?")
	if err != nil {
		return 0, fmt.Errorf("prepare: %w", err)
	}

	defer update.Close()

	changed := 0

	for _, group := range groups {
		artist := group.artist(articles)

		for i := range group.tracks {
			track := &group.tracks[i]

			filed := artist
			if filed.name == track.artist.name {
				filed = credit{}
			}

			if filed == track.filed {
				continue
			}

			_, err = update.ExecContext(ctx, filed.name, filed.key, track.id)
			if err != nil {
				return 0, fmt.Errorf("file track %d: %w", track.id, err)
			}

			changed++
		}
	}

	return changed, nil
}

// untaggedGroups reads the tracks at or under dir that have an album title and no album artist.
//
// Parameters:
//   - ctx: bounds the read.
//   - tx: the write to read in.
//   - dir: the folder's path, or "" for every track.
//
// Returns:
//   - map[folderAlbum]*albumGroup: the tracks, by folder and album title, with no tags yet.
//   - error: the read failure.
func untaggedGroups(ctx context.Context, tx *sql.Tx, dir string) (map[folderAlbum]*albumGroup, error) {
	after, before := pathsUnder(dir)

	rows, err := tx.QueryContext(ctx, `
		SELECT id, path, album, artist, artist_key, filed_artist, filed_artist_key FROM tracks
		WHERE album_artist = '' AND album != '' AND path > ? AND path < ?`, after, before)
	if err != nil {
		return nil, fmt.Errorf("read untagged tracks: %w", err)
	}

	defer rows.Close()

	groups := make(map[folderAlbum]*albumGroup)

	for rows.Next() {
		var (
			file  []byte
			album string
			track untagged
		)

		err = rows.Scan(&track.id, &file, &album, &track.artist.name, &track.artist.key, &track.filed.name,
			&track.filed.key)
		if err != nil {
			return nil, fmt.Errorf("read untagged tracks: %w", err)
		}

		at := folderAlbum{folder: filepath.Dir(string(file)), title: album}

		group := groups[at]
		if group == nil {
			group = &albumGroup{tags: make(map[string]string), tracks: nil}
			groups[at] = group
		}

		group.tracks = append(group.tracks, track)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read untagged tracks: %w", err)
	}

	return groups, nil
}

// addTags adds to groups the album artists that other files of the same folder and album name.
//
// Parameters:
//   - ctx: bounds the read.
//   - tx: the write to read in.
//   - dir: the folder's path, or "" for every track.
//   - groups: the groups to add to.
//
// Returns:
//   - error: the read failure.
func addTags(ctx context.Context, tx *sql.Tx, dir string, groups map[folderAlbum]*albumGroup) error {
	after, before := pathsUnder(dir)

	rows, err := tx.QueryContext(ctx, `
		SELECT path, album, album_artist, album_artist_key FROM tracks
		WHERE album_artist != '' AND path > ? AND path < ?`, after, before)
	if err != nil {
		return fmt.Errorf("read album artists: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			file             []byte
			album, name, key string
		)

		err = rows.Scan(&file, &album, &name, &key)
		if err != nil {
			return fmt.Errorf("read album artists: %w", err)
		}

		group := groups[folderAlbum{folder: filepath.Dir(string(file)), title: album}]
		if group == nil {
			continue
		}

		held, known := group.tags[name]
		if !known || key < held {
			group.tags[name] = key
		}
	}

	err = rows.Err()
	if err != nil {
		return fmt.Errorf("read album artists: %w", err)
	}

	return nil
}

// leads reports whether artist is lead, or starts with lead and goes on with another word.
//
// Parameters:
//   - lead: the shorter artist.
//   - artist: the artist to test.
//
// Returns:
//   - bool: whether lead is the first name in artist.
func leads(lead, artist string) bool {
	rest, ok := strings.CutPrefix(artist, lead)
	if !ok || rest == "" {
		return ok
	}

	next, _ := utf8.DecodeRuneInString(rest)

	return !unicode.IsLetter(next) && !unicode.IsDigit(next)
}
