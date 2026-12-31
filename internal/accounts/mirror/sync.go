// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// albumDigest sums up a server's albums, so two readings of them compare without either being kept.
type albumDigest struct {
	// content sums up the albums whatever their order. The tracks are copied again when it differs.
	content string
	// listing sums up what only the album listings read, which is the order of the albums and their sort titles.
	listing string
}

const (
	// pageRows is how many rows a copy requests from a server at once, which is the most a Subsonic
	// server lists in one call.
	pageRows = 500
	// staleAfter is how long an album copy counts as current before the albums are read again whatever the
	// server says of its library, which catches what a server's marker misses.
	staleAfter = 24 * time.Hour
	// digestSeparator stands between the two parts of an album digest. Neither part has one.
	digestSeparator = ":"
)

// fieldEscaper escapes the unit separator, which ends each field of an album in its digest, and the record separator
// it escapes with. Text in one field then never reads as text in the next.
var fieldEscaper = strings.NewReplacer("\x1e", "\x1e0", "\x1f", "\x1e1")

// Resync copies a server's albums and tracks again, whatever the server says of its library.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - from: the server's source.
//   - server: the server.
//
// Returns:
//   - error: [source.ErrLibraryBusy] while the server scans its library, or the failure, after
//     which the listings read the copies before.
func (s *Store) Resync(ctx context.Context, from source.Origin, server source.Mirrored) error {
	marker, err := server.Marker(ctx)
	if err != nil {
		return fmt.Errorf("ask %s of its library: %w", from.Key, err)
	}

	albums, err := readAlbums(ctx, from, server)
	if err != nil {
		return err
	}

	digest := digestOf(albums)

	err = s.writeAlbums(ctx, from, albums, marker, digest)
	if err != nil {
		return err
	}

	_, err = s.copyTracks(ctx, from, server, marker, digest.content)

	return err
}

// Sync brings the copies of a server's listings up to date with as few requests as it can.
//
// It asks the server what it says of its library. It reads the albums again only when the answer differs from the
// one the album copy was last found current at, when the server gives none, or once that is a day ago.
//
// It writes a new copy of the albums only when one of them or their order changed. It copies the tracks again only
// when an album changed, or when it has no copy of them. A change to a track that changes nothing of its album
// waits for [Store.Resync].
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - from: the server's source.
//   - server: the server.
//
// Returns:
//   - bool: whether a listing reads other rows than before.
//   - error: [source.ErrLibraryBusy] while the server scans its library, or the failure, after
//     which the listings read the copies before.
func (s *Store) Sync(ctx context.Context, from source.Origin, server source.Mirrored) (bool, error) {
	marker, err := server.Marker(ctx)
	if err != nil {
		return false, fmt.Errorf("ask %s of its library: %w", from.Key, err)
	}

	digest, changed, err := s.syncAlbums(ctx, from, server, marker)
	if err != nil {
		return false, err
	}

	copied, err := s.syncTracks(ctx, from, server, marker, digest)

	return changed || copied, err
}

// confirm records that a server's albums are as the copy of them has them now.
//
// Parameters:
//   - ctx: bounds the write.
//   - from: the server's source.
//   - marker: what the server said of its library before its albums were read.
//
// Returns:
//   - error: the write failure.
func (s *Store) confirm(ctx context.Context, from source.Origin, marker string) error {
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"UPDATE mirror_state SET marker = ?, synced = ? WHERE source = ? AND kind = ? AND revision = ?",
			marker, s.now().Unix(), from.Key, string(Albums), from.Revision)

		return err //nolint:wrapcheck // The wrap below names the write.
	})
	if err != nil {
		return fmt.Errorf("confirm the copy of %s's albums: %w", from.Key, err)
	}

	s.confirmed.Add(1)

	return nil
}

// copyTracks writes a new copy of a server's tracks and makes it the one the listings read. A
// server that lists no tracks, such as a Subsonic server without the OpenSubsonic extensions, keeps
// no copy of them. Tracks the server cannot play are left out.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - from: the server's source.
//   - server: the server.
//   - marker: what the server said of its library before the copy.
//   - content: sums up the albums the tracks are copied beside.
//
// Returns:
//   - bool: whether the listings read a new copy, which is false for a server that lists no
//     tracks.
//   - error: the request or write failure.
func (s *Store) copyTracks(
	ctx context.Context, from source.Origin, server source.Mirrored, marker, content string,
) (bool, error) {
	fill, err := s.Fill(ctx, from, Tracks)
	if err != nil {
		return false, err
	}

	err = copyPages(
		func(offset int) (catalog.Page[catalog.DatedTrack], error) {
			return server.DatedTracks(ctx, catalog.ListQuery{Offset: offset, Limit: pageRows})
		},
		trackIdentity,
		func(tracks []catalog.DatedTrack) error {
			return fill.Tracks(ctx, slices.DeleteFunc(tracks, func(track catalog.DatedTrack) bool {
				return track.Unplayable
			}))
		},
	)

	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("copy the tracks of %s: %w", from.Key, err)
	default:
		return true, fill.Done(ctx, marker, content)
	}
}

// syncAlbums reads a server's albums again unless the copy the mirror has is current, and writes a new copy when
// they differ from it.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - from: the server's source.
//   - server: the server.
//   - marker: what the server says of its library, or "" when it says nothing.
//
// Returns:
//   - content: sums up the albums the listings read.
//   - changed: whether the listings read a new copy.
//   - err: the request or write failure.
//
//nolint:nonamedreturns // The content and the flag read apart by name.
func (s *Store) syncAlbums(
	ctx context.Context, from source.Origin, server source.Mirrored, marker string,
) (content string, changed bool, err error) {
	held, err := s.State(ctx, from, Albums)
	if err != nil && !errors.Is(err, ErrNoCopy) {
		return "", false, err
	}

	// A copy that was never made has the zero time, which is more than a day ago.
	if marker != "" && marker == held.Marker && s.now().Sub(held.Synced) < staleAfter {
		content, _, _ = strings.Cut(held.Digest, digestSeparator)

		return content, false, nil
	}

	albums, err := readAlbums(ctx, from, server)
	if err != nil {
		return "", false, err
	}

	digest := digestOf(albums)
	if digest.String() == held.Digest {
		return digest.content, false, s.confirm(ctx, from, marker)
	}

	err = s.writeAlbums(ctx, from, albums, marker, digest)
	if err != nil {
		return "", false, err
	}

	return digest.content, true, nil
}

// syncTracks copies a server's tracks again unless the mirror has a copy made beside the albums
// the listings read.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - from: the server's source.
//   - server: the server.
//   - marker: what the server says of its library, or "" when it says nothing.
//   - content: sums up the albums the listings read.
//
// Returns:
//   - bool: whether the listings read a new copy of the tracks.
//   - error: the request or write failure.
func (s *Store) syncTracks(
	ctx context.Context, from source.Origin, server source.Mirrored, marker, content string,
) (bool, error) {
	held, err := s.State(ctx, from, Tracks)

	switch {
	case err == nil && held.Digest == content:
		return false, nil
	case err != nil && !errors.Is(err, ErrNoCopy):
		return false, err
	default:
		return s.copyTracks(ctx, from, server, marker, content)
	}
}

// writeAlbums writes a new copy of a server's albums, 500 at a time, and makes it the one the listings read.
//
// Parameters:
//   - ctx: bounds the writes.
//   - from: the server's source.
//   - albums: every album of the server, in the server's order.
//   - marker: what the server said of its library before the albums were read.
//   - digest: the digest of the albums.
//
// Returns:
//   - error: the write failure.
func (s *Store) writeAlbums(
	ctx context.Context, from source.Origin, albums []catalog.Album, marker string, digest albumDigest,
) error {
	fill, err := s.Fill(ctx, from, Albums)
	if err != nil {
		return err
	}

	for page := range slices.Chunk(albums, pageRows) {
		err = fill.Albums(ctx, page)
		if err != nil {
			return err
		}
	}

	return fill.Done(ctx, marker, digest.String())
}

// String returns the digest as the album copy keeps it.
//
// Returns:
//   - string: the two parts, the content first.
func (d albumDigest) String() string {
	return d.content + digestSeparator + d.listing
}

// digestOf sums up everything an album copy keeps of a server's albums.
//
// Parameters:
//   - albums: the albums, in the server's order.
//
// Returns:
//   - albumDigest: the digest.
func digestOf(albums []catalog.Album) albumDigest {
	var sum uint64

	listing, escaped := fnv.New64a(), fieldEscaper.Replace

	// A hash never fails to write.
	for i := range albums {
		album := &albums[i]
		hash := fnv.New64a()

		_, _ = fmt.Fprintf(hash, "%s\x1f%s\x1f%s\x1f%s\x1f%s\x1f%d\x1f%d\x1f%d\x1f%d", escaped(album.Ref),
			escaped(album.Title), escaped(album.Artist), escaped(album.ArtistRef), escaped(album.Genre), album.Year,
			album.Tracks, album.Duration, addedOf(album.Added))
		_, _ = fmt.Fprintf(listing, "%s\x1f%s\x1f", escaped(album.Ref), escaped(album.SortTitle))

		sum += hash.Sum64()
	}

	return albumDigest{
		content: strconv.Itoa(len(albums)) + "/" + strconv.FormatUint(sum, 16),
		listing: strconv.FormatUint(listing.Sum64(), 16),
	}
}

// readAlbums reads every album of a server, each once.
//
// Parameters:
//   - ctx: bounds the requests.
//   - from: the server's source.
//   - server: the server.
//
// Returns:
//   - []catalog.Album: the albums, in the server's order of its newest albums.
//   - error: the request failure.
func readAlbums(ctx context.Context, from source.Origin, server source.Mirrored) ([]catalog.Album, error) {
	var albums []catalog.Album

	err := copyPages(
		func(offset int) (catalog.Page[catalog.Album], error) {
			return server.Albums(ctx, catalog.AlbumQuery{
				Artist: "", Genre: "", Decade: 0, Offset: offset, Limit: pageRows, Sort: catalog.SortAdded,
				Reversed: false,
			})
		},
		func(album *catalog.Album) string { return album.Ref },
		func(page []catalog.Album) error {
			albums = append(albums, page...)

			return nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("read the albums of %s: %w", from.Key, err)
	}

	return albums, nil
}
