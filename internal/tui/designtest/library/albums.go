// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// AlbumsBrowser is a source's browser that lists albums, the albums of each artist and the tracks
// of any album from memory. It records what it is asked, along with the error of the context each
// call ran under. Its calls fail with the context's error once the context ends, as a server's
// would.
type AlbumsBrowser struct {
	// Err fails every call when set.
	Err error
	// ByArtist holds the albums of each artist, by the artist's Ref. A query for an artist lists
	// them, with their count as the total.
	ByArtist map[string][]catalog.Album
	// Listing holds the albums, in the listing's order.
	Listing []catalog.Album
	// Tracks are the tracks AlbumTracks returns for any album.
	Tracks []catalog.Track
	// Queries records the album queries, in order.
	Queries []catalog.AlbumQuery
	// AlbumCtxErrs records the error of the context of each Albums call when it was made.
	AlbumCtxErrs []error
	// Refs records the album refs AlbumTracks was asked for, in order.
	Refs []string
	// TrackCtxErrs records the error of the context of each AlbumTracks call when it was made.
	TrackCtxErrs []error
	// Total is the total Albums reports, or [catalog.TotalUnknown].
	Total int
	// FailFrom fails every page that starts at or past it, when it is above zero.
	FailFrom int
	// Slow is how long each page after the first takes to arrive, as a slow server's would, or 0
	// for no wait.
	Slow time.Duration
	// Counted makes AlbumTracks return, while Tracks is nil, as many tracks as the listed album
	// with the ref counts, which last as long as the album in all.
	Counted bool
	// mu guards the records of the calls, which calls running at once make, as a page of favorite
	// albums looks up its albums' tracks.
	mu sync.Mutex
}

// AlbumsBrowser serves the Albums view's tests as a source and as its favorite albums.
var _ source.Browser = (*AlbumsBrowser)(nil)

// errPageFailed is the failure AlbumsBrowser reports for a page from its FailFrom on.
var errPageFailed = errors.New("page failed")

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error is recorded and fails the call.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the context's error, or Err.
func (b *AlbumsBrowser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	b.mu.Lock()

	b.Refs = append(b.Refs, album)
	b.TrackCtxErrs = append(b.TrackCtxErrs, ctx.Err())
	b.mu.Unlock()

	if ctx.Err() != nil {
		return nil, fmt.Errorf("list album: %w", ctx.Err())
	}

	if b.Err != nil {
		return nil, b.Err
	}

	if b.Tracks == nil && b.Counted {
		return b.counted(album), nil
	}

	return slices.Clone(b.Tracks), nil
}

// Albums records the query and returns its page of the listing, or of the artist's albums. Rows
// past the listing, up to a Total that counts more, are filler albums.
//
// Parameters:
//   - ctx: the context, whose error is recorded and fails the call.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, with Total as its total, or the artist's album count.
//   - error: the context's error, Err, or a failure for a page from FailFrom on.
func (b *AlbumsBrowser) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.mu.Lock()

	b.Queries = append(b.Queries, query)
	b.AlbumCtxErrs = append(b.AlbumCtxErrs, ctx.Err())
	b.mu.Unlock()

	switch {
	case ctx.Err() != nil:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, fmt.Errorf("list albums: %w", ctx.Err())
	case b.Err != nil:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, b.Err
	case b.FailFrom > 0 && query.Offset >= b.FailFrom:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, errPageFailed
	}

	err := b.wait(ctx, query.Offset)
	if err != nil {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, err
	}

	listing, total := b.Listing, b.Total
	if query.Artist != "" {
		listing = b.ByArtist[query.Artist]
		total = len(listing)
	}

	if query.Genre != "" || query.Decade != 0 {
		listing = shelved(listing, &query)
		total = len(listing)
	}

	key := ""
	if len(listing) > 0 {
		key = listing[0].Source
	}

	filler := func(index int) catalog.Album { return fillerAlbum(key, index) }
	page := padded(listing, catalog.ListQuery{Offset: query.Offset, Limit: query.Limit}, total, filler)

	return catalog.Page[catalog.Album]{Items: page, Total: total}, nil
}

// From lists the albums of the listing as the favorite albums of a source, in the listing's
// order, as the favorites library lists them. Each keeps its added time. The page is recorded as
// an album query.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - _: the kind, which is always album.
//   - _: the source's key, which every album of the listing has.
//   - query: the page.
//
// Returns:
//   - catalog.Page[favorites.Favorite]: the page, with the listing's total.
//   - error: the failure Albums gives.
func (b *AlbumsBrowser) From(
	ctx context.Context, _ favorites.Kind, _ string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	// A limit of 0 or less asks for every favorite from the offset, as the favorites' own listing
	// reads it.
	limit := query.Limit
	if limit <= 0 {
		limit = max(b.Total, len(b.Listing))
	}

	page, err := b.Albums(ctx, catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: query.Offset, Limit: limit, Sort: catalog.SortAdded,
		Reversed: false,
	})
	if err != nil {
		return catalog.Page[favorites.Favorite]{Items: nil, Total: 0}, err
	}

	favs := make([]favorites.Favorite, 0, len(page.Items))

	for i := range page.Items {
		fav := favorites.FromAlbum(&page.Items[i])

		fav.Added = page.Items[i].Added
		favs = append(favs, fav)
	}

	return catalog.Page[favorites.Favorite]{Items: favs, Total: page.Total}, nil
}

// Offsets returns the offsets of the album queries, in order.
//
// Returns:
//   - []int: the offsets.
func (b *AlbumsBrowser) Offsets() []int {
	b.mu.Lock()
	defer b.mu.Unlock()

	all := make([]int, 0, len(b.Queries))
	for _, query := range b.Queries {
		all = append(all, query.Offset)
	}

	return all
}

// counted returns as many tracks as the listed album with ref counts, each an equal share of its
// length.
//
// Parameters:
//   - ref: the album's ref.
//
// Returns:
//   - []catalog.Track: the tracks, or none for an album that is not in the listing.
func (b *AlbumsBrowser) counted(ref string) []catalog.Track {
	at := slices.IndexFunc(b.Listing, func(album catalog.Album) bool { return album.Ref == ref })
	if at < 0 || b.Listing[at].Tracks == 0 {
		return nil
	}

	album := b.Listing[at]
	tracks := make([]catalog.Track, 0, album.Tracks)

	for i := range album.Tracks {
		tracks = append(tracks, catalog.Track{
			Source: album.Source, Ref: ref + "/" + strconv.Itoa(i+1), Title: strconv.Itoa(i + 1), Artist: album.Artist,
			ArtistRef: "", Album: album.Title, AlbumRef: ref, Genre: "", Format: audio.Format{}, Gain: audio.Gain{},
			Year: album.Year, Disc: 0, Number: i + 1, Duration: album.Duration / time.Duration(album.Tracks),
		})
	}

	return tracks
}

// wait holds a page after the first for as long as Slow says, as a slow server would.
//
// Parameters:
//   - ctx: the call's context, which ends the wait.
//   - offset: where the page starts.
//
// Returns:
//   - error: the context's error when it ended first, or nil.
func (b *AlbumsBrowser) wait(ctx context.Context, offset int) error {
	if b.Slow <= 0 || offset == 0 {
		return nil
	}

	select {
	case <-time.After(b.Slow):
		return nil
	case <-ctx.Done():
		return fmt.Errorf("list albums: %w", ctx.Err())
	}
}

// shelved returns the albums of a listing that are in the genre and the decade of a query.
//
// Parameters:
//   - listing: the albums.
//   - query: the query, whose genre and decade keep to where they are set.
//
// Returns:
//   - []catalog.Album: the albums, in the listing's order.
func shelved(listing []catalog.Album, query *catalog.AlbumQuery) []catalog.Album {
	return slices.DeleteFunc(slices.Clone(listing), func(album catalog.Album) bool {
		return (query.Genre != "" && album.Genre != query.Genre) ||
			(query.Decade != 0 && (album.Year < query.Decade || album.Year >= query.Decade+catalog.DecadeYears))
	})
}
