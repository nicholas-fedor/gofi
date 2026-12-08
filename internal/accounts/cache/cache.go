// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"container/list"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// browser is a [source.Browser] that keeps the answers of another one in memory. It keeps one
// answer per request, up to a fixed number of answers. It drops the least recently used one to
// make room. An answer older than its time to live is asked for again. Errors and the answers
// to canceled calls are never kept.
//
// Answers are copied in and out, so callers cannot change what the cache stores. A browser is
// safe for concurrent use, and it never holds its lock while it waits on the browser behind it.
//
// A browser caches the [source.Browser] methods, and the listings of the connection [Wrap] puts
// it in front of: its artists, its tracks and its playlists.
type browser struct {
	// next is the browser behind the cache, called for each request the cache has no fresh answer
	// for.
	next source.Browser
	// artists lists the artists behind the cache, or is nil.
	artists source.ArtistBrowser
	// tracks lists the tracks behind the cache, or is nil.
	tracks source.TrackBrowser
	// playlists lists the playlists behind the cache, or is nil.
	playlists source.PlaylistBrowser
	// entries maps each request to its kept answer.
	entries map[request]*entry
	// order holds the kept requests, most recently used first.
	order *list.List
	// ttl is how long an answer is fresh after the cache stores it.
	ttl time.Duration
	// rows is the most rows the kept answers may contain at once.
	rows int
	// held is how many rows the kept answers hold.
	held int
	// generation counts the calls to Refresh and the playlist changes. A call keeps its answer only
	// when neither ran while it waited on next.
	generation uint64
	// mu guards entries, order and generation.
	mu sync.Mutex
}

// request identifies one call to the browser behind a cache, and keys the answer kept for it.
//
// An Albums or a Playlists call fills in every field of its query. Queries that differ in any
// field never share an answer, even when only their order differs.
type request struct {
	// ref is the artist Ref of an Albums call, the album Ref of an AlbumTracks call, the
	// playlist Ref of a PlaylistTracks call, or "" for the artist, track and playlist listings.
	ref string
	// genre is the genre of an Albums call, or "" for every genre and the other methods.
	genre string
	// decade is the decade of an Albums call, or 0 for every year and the other methods.
	decade int
	// offset is how many entries come before the page of a listing, or 0 for AlbumTracks and
	// PlaylistTracks.
	offset int
	// limit is the most entries the page of a listing may have, or 0 for AlbumTracks and
	// PlaylistTracks.
	limit int
	// sort is the order of an Albums call, or [catalog.SortAdded] for the other methods.
	sort catalog.AlbumSort
	// lists is the order of a Playlists call, or 0 for the other methods.
	lists catalog.PlaylistSort
	// tracks is the order of a Tracks call, or [catalog.TrackArtist] for the other methods.
	tracks catalog.TrackSort
	// artists is the order of an Artists call, or [catalog.ArtistName] for the other methods.
	artists catalog.ArtistSort
	// kind is the method called.
	kind kind
	// reversed reports whether an Albums, an Artists or a Tracks call runs its order the other
	// way, and is false for the other methods.
	reversed bool
}

// kind says which method of the browser behind a cache a request calls.
type kind int

// entry is one kept answer.
type entry struct {
	// expires is when the answer goes stale.
	expires time.Time
	// el is the answer's element in the order list of its browser. Its value is the request.
	el *list.Element
	// answer is what next returned.
	answer answer
}

// answer is what next returned for one request. The slices of a kept answer are never written
// to, so readers copy them without holding the lock.
type answer struct {
	// tracks are the tracks an AlbumTracks or a PlaylistTracks call returned.
	tracks []catalog.Track
	// playlists is the page a Playlists call returned.
	playlists catalog.Page[catalog.Playlist]
	// albums is the page an Albums call returned.
	albums catalog.Page[catalog.Album]
	// artists is the page an Artists call returned.
	artists catalog.Page[catalog.Artist]
	// trackPage is the page a Tracks call returned.
	trackPage catalog.Page[catalog.Track]
}

// The methods a request can call.
const (
	// kindAlbums calls [source.Browser.Albums].
	kindAlbums kind = iota + 1
	// kindAlbumTracks calls [source.Browser.AlbumTracks].
	kindAlbumTracks
	// kindArtists calls [source.ArtistBrowser.Artists].
	kindArtists
	// kindTracks calls [source.TrackBrowser.Tracks].
	kindTracks
	// kindPlaylists calls [source.PlaylistBrowser.Playlists].
	kindPlaylists
	// kindPlaylistTracks calls [source.PlaylistBrowser.PlaylistTracks].
	kindPlaylistTracks
)

// The time to live and the size callers pass to [Wrap] for a live source.
const (
	// DefaultTTL is how long an answer is fresh.
	DefaultTTL = 10 * time.Minute
	// DefaultRows is how many rows a source's cache keeps across its answers, about 10 MB of
	// tracks.
	DefaultRows = 25_000
)

// The cache implements the browser and every listing.
var (
	_ source.Browser         = (*browser)(nil)
	_ source.ArtistBrowser   = (*browser)(nil)
	_ source.TrackBrowser    = (*browser)(nil)
	_ source.PlaylistBrowser = (*browser)(nil)
)

// newBrowser returns a cache in front of a browser. The cache keeps answers up to a limit of
// rows, each for a time to live. It keeps nothing when the time to live is zero or less or the
// limit is below one, and then it passes each call to the browser behind it.
// It caches the [source.Browser] methods only, and [Wrap] caches the listings of a connection
// too.
//
// Parameters:
//   - next: the browser called for what the cache has not kept.
//   - ttl: how long an answer is fresh, such as [DefaultTTL].
//   - rows: the most rows the kept answers may contain at once, such as [DefaultRows].
//
// Returns:
//   - *browser: the cache.
func newBrowser(next source.Browser, ttl time.Duration, rows int) *browser {
	return &browser{
		next: next, artists: nil, tracks: nil, playlists: nil, entries: make(map[request]*entry), order: list.New(),
		ttl: ttl, rows: rows, held: 0, generation: 0, mu: sync.Mutex{},
	}
}

// AlbumTracks returns the tracks of the album whose Ref is album. It answers from the cache
// when it holds a fresh answer, and asks next otherwise.
//
// Parameters:
//   - ctx: bounds the call to next.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks, which the caller may change.
//   - error: the failure next returned.
func (b *browser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return b.trackList(ctx, kindAlbumTracks, album, b.next.AlbumTracks)
}

// Albums returns one page of albums. It answers from the cache when it holds a fresh answer for
// the same query in the same order. Otherwise it asks next. A [catalog.SortRandom] page is kept
// like any other. The same sample comes back until it goes stale or Refresh drops it.
//
// Parameters:
//   - ctx: bounds the call to next.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, whose albums the caller may change.
//   - error: the failure next returned.
func (b *browser) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	req := request{
		ref: query.Artist, genre: query.Genre, decade: query.Decade, offset: query.Offset, limit: query.Limit,
		sort: query.Sort, lists: 0, tracks: catalog.TrackArtist, artists: catalog.ArtistName, kind: kindAlbums,
		reversed: query.Reversed,
	}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().albums, nil
	}

	page, err := b.next.Albums(ctx, query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err //nolint:wrapcheck // The cache passes next's error through unchanged.
	}

	b.keep(ctx, req, gen, answer{
		albums: page, artists: catalog.Page[catalog.Artist]{}, trackPage: catalog.Page[catalog.Track]{},
		playlists: catalog.Page[catalog.Playlist]{}, tracks: nil,
	})

	return page, nil
}

// evict drops the least recently used answers until the rows of the kept ones are within the
// browser's limit. The caller holds the browser's lock.
func (b *browser) evict() {
	for b.held > b.rows && b.order.Len() > 0 {
		if old, ok := b.order.Remove(b.order.Back()).(request); ok {
			b.held -= b.entries[old].answer.rows()
			delete(b.entries, old)
		}
	}
}

// keep holds a copy of ans as the answer to req and marks it as the most recently used. It
// keeps nothing when the call was canceled or when the cache's time to live is zero or less. It
// does not keep an answer that alone has more rows than the cache keeps. Nor does it keep
// anything when Refresh ran after gen was read.
//
// Parameters:
//   - ctx: the context of the call to next.
//   - req: the request.
//   - gen: the generation lookup returned before next was asked.
//   - ans: what next returned.
func (b *browser) keep(ctx context.Context, req request, gen uint64, ans answer) {
	if ctx.Err() != nil || b.ttl <= 0 || ans.rows() > b.rows {
		return
	}

	kept := ans.clone()

	b.mu.Lock()
	defer b.mu.Unlock()

	if gen != b.generation {
		return
	}

	expires := time.Now().Add(b.ttl)

	if held, ok := b.entries[req]; ok {
		b.held += kept.rows() - held.answer.rows()

		held.answer, held.expires = kept, expires
		b.order.MoveToFront(held.el)
		b.evict()

		return
	}

	b.entries[req] = &entry{expires: expires, el: b.order.PushFront(req), answer: kept}

	b.held += kept.rows()
	b.evict()
}

// lookup finds the fresh answer kept for req and marks it as the most recently used. It drops
// the answer once it is stale.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - answer: the kept answer, which the caller copies before handing it out.
//   - uint64: the generation, which the caller passes to keep once next answers.
//   - bool: whether a fresh answer was found.
func (b *browser) lookup(req request) (answer, uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	held, ok := b.entries[req]
	if !ok {
		return answer{}, b.generation, false
	}

	if !time.Now().Before(held.expires) {
		b.order.Remove(held.el)

		b.held -= held.answer.rows()
		delete(b.entries, req)

		return answer{}, b.generation, false
	}

	b.order.MoveToFront(held.el)

	return held.answer, b.generation, true
}

// refresh drops every kept answer. The next call for each request fetches it again from the
// browser behind the cache. A call that is waiting on that browser when refresh runs still
// returns its answer, but the cache does not keep it.
func (b *browser) refresh() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.generation++

	clear(b.entries)
	b.order.Init()

	b.held = 0
}

// trackList returns the tracks of the album or the playlist whose Ref is ref. It answers from the
// cache when it holds a fresh answer, and asks fetch otherwise.
//
// Parameters:
//   - ctx: bounds the call to fetch.
//   - kind: the method called, for an album's tracks or a playlist's.
//   - ref: the Ref of the album or the playlist.
//   - fetch: asks the source behind the cache for the tracks.
//
// Returns:
//   - []catalog.Track: the tracks, which the caller may change.
//   - error: the failure fetch returned.
func (b *browser) trackList(
	ctx context.Context, kind kind, ref string, fetch func(ctx context.Context, ref string) ([]catalog.Track, error),
) ([]catalog.Track, error) {
	req := request{
		ref: ref, genre: "", decade: 0, offset: 0, limit: 0, sort: catalog.SortAdded, lists: 0,
		tracks: catalog.TrackArtist, artists: catalog.ArtistName, kind: kind, reversed: false,
	}

	held, gen, ok := b.lookup(req)
	if ok {
		return held.clone().tracks, nil
	}

	tracks, err := fetch(ctx, ref)
	if err != nil {
		return nil, err
	}

	b.keep(ctx, req, gen, answer{
		albums: catalog.Page[catalog.Album]{}, artists: catalog.Page[catalog.Artist]{},
		trackPage: catalog.Page[catalog.Track]{}, playlists: catalog.Page[catalog.Playlist]{}, tracks: tracks,
	})

	return tracks, nil
}

// clone returns a copy of the answer that shares no slice with it.
//
// Returns:
//   - answer: the copy.
func (a answer) clone() answer {
	return answer{
		albums:    clonePage(a.albums),
		artists:   clonePage(a.artists),
		trackPage: clonePage(a.trackPage),
		playlists: clonePage(a.playlists),
		tracks:    slices.Clone(a.tracks),
	}
}

// rows returns how many rows the answer has. An empty answer counts as one row.
//
// Returns:
//   - int: the rows.
func (a answer) rows() int {
	return max(len(a.albums.Items)+len(a.artists.Items)+len(a.trackPage.Items)+len(a.playlists.Items)+len(a.tracks), 1)
}

// clonePage returns a copy of page that shares no slice with it.
//
// Parameters:
//   - page: the page.
//
// Returns:
//   - catalog.Page[T]: the copy.
func clonePage[T any](page catalog.Page[T]) catalog.Page[T] {
	return catalog.Page[T]{Items: slices.Clone(page.Items), Total: page.Total}
}
