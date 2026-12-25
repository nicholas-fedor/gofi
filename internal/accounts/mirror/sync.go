// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// albumSum sums up the albums of a copy, whatever order they were added in.
type albumSum struct {
	// sum is the sum of each album's hash.
	sum uint64
	// count is how many albums were added.
	count int
}

const (
	// pageRows is how many rows a copy requests from a server at once, which is the most a Subsonic
	// server lists in one call.
	pageRows = 500
	// staleAfter is how old an album copy grows before it is made again whatever the server says of
	// its library, which catches what a server's marker misses.
	staleAfter = 24 * time.Hour
)

// errRepeats is returned for a listing with two pages in a row that have no new row.
var errRepeats = errors.New("the server lists the same rows again and again")

// Resync copies a server's albums and tracks again, whatever the server says of its library.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//
// Returns:
//   - error: [source.ErrLibraryBusy] while the server scans its library, or the failure, after
//     which the listings read the copies before.
func (s *Store) Resync(ctx context.Context, key string, server source.Mirrored) error {
	marker, err := server.Marker(ctx)
	if err != nil {
		return fmt.Errorf("ask %s of its library: %w", key, err)
	}

	digest, err := s.copyAlbums(ctx, key, server, marker)
	if err != nil {
		return err
	}

	_, err = s.copyTracks(ctx, key, server, marker, digest)

	return err
}

// Sync brings the copies of a server's listings up to date with as few requests as it can.
//
// It asks the server what it says of its library.
//
// It copies the albums again only when the answer differs from the one the album copy was made at,
// when the server gives none, or once the copy is a day old. It copies the tracks again only when
// the albums changed, or when it has no copy of them. A change to a track that changes nothing of
// its album waits for [Store.Resync].
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//
// Returns:
//   - bool: whether a listing reads other rows than before.
//   - error: [source.ErrLibraryBusy] while the server scans its library, or the failure, after
//     which the listings read the copies before.
func (s *Store) Sync(ctx context.Context, key string, server source.Mirrored) (bool, error) {
	marker, err := server.Marker(ctx)
	if err != nil {
		return false, fmt.Errorf("ask %s of its library: %w", key, err)
	}

	digest, changed, err := s.syncAlbums(ctx, key, server, marker)
	if err != nil {
		return false, err
	}

	copied, err := s.syncTracks(ctx, key, server, marker, digest)

	return changed || copied, err
}

// copyAlbums writes a new copy of a server's albums and makes it the one the listings read. It asks
// for them in the server's order of its newest albums, which the copy keeps.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//   - marker: what the server said of its library before the copy.
//
// Returns:
//   - string: the digest of the albums copied.
//   - error: the request or write failure.
func (s *Store) copyAlbums(ctx context.Context, key string, server source.Mirrored, marker string) (string, error) {
	fill, err := s.Fill(ctx, key, Albums)
	if err != nil {
		return "", err
	}

	var sum albumSum

	err = copyPages(
		func(offset int) (catalog.Page[catalog.Album], error) {
			return server.Albums(ctx, catalog.AlbumQuery{
				Artist: "", Genre: "", Decade: 0, Offset: offset, Limit: pageRows, Sort: catalog.SortAdded,
				Reversed: false,
			})
		},
		func(album *catalog.Album) string { return album.Ref },
		func(albums []catalog.Album) error {
			for i := range albums {
				sum.add(&albums[i])
			}

			return fill.Albums(ctx, albums)
		},
	)
	if err != nil {
		return "", fmt.Errorf("copy the albums of %s: %w", key, err)
	}

	digest := sum.String()

	return digest, fill.Done(ctx, marker, digest)
}

// copyTracks writes a new copy of a server's tracks and makes it the one the listings read. A
// server that lists no tracks, such as a Subsonic server without the OpenSubsonic extensions, keeps
// no copy of them. Tracks the server cannot play are left out.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//   - marker: what the server said of its library before the copy.
//   - digest: the digest of the album copy the tracks are copied beside.
//
// Returns:
//   - bool: whether the listings read a new copy, which is false for a server that lists no
//     tracks.
//   - error: the request or write failure.
func (s *Store) copyTracks(
	ctx context.Context, key string, server source.Mirrored, marker, digest string,
) (bool, error) {
	fill, err := s.Fill(ctx, key, Tracks)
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
		return false, fmt.Errorf("copy the tracks of %s: %w", key, err)
	default:
		return true, fill.Done(ctx, marker, digest)
	}
}

// syncAlbums copies a server's albums again unless the copy the mirror has is current. A current
// copy is less than a day old and was made at what the server says of its library now.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//   - marker: what the server says of its library, or "" when it says nothing.
//
// Returns:
//   - digest: the digest of the albums the listings read.
//   - changed: whether a new copy holds other albums than the one before it.
//   - err: the request or write failure.
//
//nolint:nonamedreturns // The digest and the flag read apart by name.
func (s *Store) syncAlbums(
	ctx context.Context, key string, server source.Mirrored, marker string,
) (digest string, changed bool, err error) {
	held, err := s.State(ctx, key, Albums)
	if err != nil && !errors.Is(err, ErrNoCopy) {
		return "", false, err
	}

	// A copy that was never made has the zero time, which is more than a day ago.
	if marker != "" && marker == held.Marker && s.now().Sub(held.Synced) < staleAfter {
		return held.Digest, false, nil
	}

	digest, err = s.copyAlbums(ctx, key, server, marker)
	if err != nil {
		return "", false, err
	}

	return digest, digest != held.Digest, nil
}

// syncTracks copies a server's tracks again unless the mirror has a copy made beside the albums
// the listings read.
//
// Parameters:
//   - ctx: bounds the requests and the writes.
//   - key: the key of the server's source.
//   - server: the server.
//   - marker: what the server says of its library, or "" when it says nothing.
//   - digest: the digest of the albums the listings read.
//
// Returns:
//   - bool: whether the listings read a new copy of the tracks.
//   - error: the request or write failure.
func (s *Store) syncTracks(
	ctx context.Context, key string, server source.Mirrored, marker, digest string,
) (bool, error) {
	held, err := s.State(ctx, key, Tracks)

	switch {
	case err == nil && held.Digest == digest:
		return false, nil
	case err != nil && !errors.Is(err, ErrNoCopy):
		return false, err
	default:
		return s.copyTracks(ctx, key, server, marker, digest)
	}
}

// String returns the digest of the albums added.
//
// Returns:
//   - string: how many albums were added and then the sum of their hashes.
func (a *albumSum) String() string {
	return strconv.Itoa(a.count) + "/" + strconv.FormatUint(a.sum, 16)
}

// add adds an album, with what the copy keeps of it.
//
// Parameters:
//   - album: the album.
func (a *albumSum) add(album *catalog.Album) {
	hash := fnv.New64a()

	// A hash never fails to write.
	_, _ = fmt.Fprintf(hash, "%s\x1f%s\x1f%s\x1f%s\x1f%s\x1f%d\x1f%d\x1f%d\x1f%d", album.Ref, album.Title, album.Artist,
		album.ArtistRef, album.Genre, album.Year, album.Tracks, album.Duration, addedOf(album.Added))

	a.sum += hash.Sum64()
	a.count++
}

// copyPages reads a whole listing a page of 500 rows at a time and hands each page's rows on.
//
// A row the listing gives twice, such as when it shifts between two pages, is handed on once. The
// listing ends at an empty page, or at a page with a new row that reaches the size the listing tells.
//
// A page without a new row is passed over, since a library that changes during the copy moves rows to later
// pages. A second one in a row fails the copy, since the server then seems to ignore the offset.
//
// Parameters:
//   - list: returns the page of the listing that starts at an offset.
//   - ref: returns what identifies a row.
//   - keep: takes each page's rows, without the ones handed on before.
//
// Returns:
//   - error: the failure of list or keep, or of a listing that repeats itself.
func copyPages[Row any](
	list func(offset int) (catalog.Page[Row], error), ref func(row *Row) string, keep func(rows []Row) error,
) error {
	seen := map[string]struct{}{}
	repeated := false // Whether the page before had no new row.

	for offset := 0; ; {
		page, err := list(offset)
		if err != nil || len(page.Items) == 0 {
			return err
		}

		fresh := unseen(page.Items, ref, seen)
		if len(fresh) == 0 && repeated {
			return errRepeats
		}

		repeated = len(fresh) == 0

		err = keep(fresh)
		if err != nil {
			return err
		}

		offset += len(page.Items)
		if !repeated && page.Total != catalog.TotalUnknown && offset >= page.Total {
			return nil
		}
	}
}

// trackIdentity returns what tells a listed track from the others.
//
// A server may list many tracks without an ID, which it cannot play. Those are told apart by what else the
// server says of them. A track with an ID that cannot be played yet differs from the same track once it can.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - string: the Ref of a playable track, or the Ref of another with its artist, album, title, and numbers.
func trackIdentity(track *catalog.DatedTrack) string {
	if !track.Unplayable {
		return track.Track.Ref
	}

	return fmt.Sprintf("\x1f%s\x1f%s\x1f%s\x1f%s\x1f%s\x1f%d\x1f%d", track.Track.Ref, track.Track.Artist,
		track.Track.Album, track.Track.AlbumRef, track.Track.Title, track.Track.Disc, track.Track.Number)
}

// unseen returns the rows of a page that no page before it had, and remembers them.
//
// Parameters:
//   - rows: the page's rows.
//   - ref: returns what identifies a row.
//   - seen: has what identifies each row read so far. The rows of the page are added to it.
//
// Returns:
//   - []Row: the rows, in a new slice.
func unseen[Row any](rows []Row, ref func(row *Row) string, seen map[string]struct{}) []Row {
	fresh := make([]Row, 0, len(rows))

	for i := range rows {
		id := ref(&rows[i])
		if _, twice := seen[id]; twice {
			continue
		}

		seen[id] = struct{}{}

		fresh = append(fresh, rows[i])
	}

	return fresh
}
