// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// library is a made-up music server whose listings the mirror copies. It counts each kind of
// request, and the tests change what it holds and says between copies.
type library struct {
	// markerErr fails the next answers about the library, or is nil.
	markerErr error
	// albumsErr fails the album pages that start past the first, or is nil.
	albumsErr error
	// tracksErr fails every track page, or is nil.
	tracksErr error
	// marker is what the server says of its library.
	marker string
	// albums are the albums, in listing order.
	albums []catalog.Album
	// tracks are the tracks, in listing order.
	tracks []catalog.Track
	// unplayable has the refs of the tracks the server cannot play. It cannot play one without a ref either.
	unplayable map[string]bool
	// markers counts the answers about the library.
	markers int
	// albumPages counts the album pages asked for.
	albumPages int
	// trackPages counts the track pages asked for.
	trackPages int
	// mu guards every field.
	mu sync.Mutex
	// uncounted makes the track listing leave its size out.
	uncounted bool
	// grows adds an album to the front of the listing after its first page.
	grows bool
}

// errDown is the failure of a server that cannot be reached.
var errDown = errors.New("connection refused")

var _ source.Mirrored = (*library)(nil)

// Albums returns a page of the albums with their count.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the failure the test set, for a page past the first.
func (l *library) Albums(_ context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.albumPages++

	if l.albumsErr != nil && query.Offset > 0 {
		return catalog.Page[catalog.Album]{}, l.albumsErr
	}

	page := catalog.Page[catalog.Album]{Items: paged(l.albums, query.Offset, query.Limit), Total: len(l.albums)}

	if l.grows && query.Offset == 0 {
		l.albums = append([]catalog.Album{{Source: server, Ref: "al-new", Title: "A New Album"}}, l.albums...)
	}

	return page, nil
}

// Marker returns what the server says of its library.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - string: the marker.
//   - error: the failure the test set.
func (l *library) Marker(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.markers++

	source.Answered(ctx)

	return l.marker, l.markerErr
}

// DatedTracks returns a page of the tracks, each with when the server added it, and their count
// unless the listing leaves it out.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the page.
//   - error: the failure the test set.
func (l *library) DatedTracks(
	_ context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.DatedTrack], error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.trackPages++

	if l.tracksErr != nil {
		return catalog.Page[catalog.DatedTrack]{}, l.tracksErr
	}

	total := len(l.tracks)
	if l.uncounted {
		total = catalog.TotalUnknown
	}

	page := paged(datedOf(l.tracks), query.Offset, query.Limit)
	for i := range page {
		page[i].Unplayable = page[i].Track.Ref == "" || l.unplayable[page[i].Track.Ref]
	}

	return catalog.Page[catalog.DatedTrack]{Items: page, Total: total}, nil
}

// asked returns how many requests of each kind the server answered.
//
// Returns:
//   - [3]int: the answers about the library, the album pages, and the track pages.
func (l *library) asked() [3]int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return [3]int{l.markers, l.albumPages, l.trackPages}
}

// set changes the server under its lock.
//
// Parameters:
//   - change: makes the change.
func (l *library) set(change func(l *library)) {
	l.mu.Lock()
	defer l.mu.Unlock()

	change(l)
}

// paged returns the rows of one page of a listing.
//
// Parameters:
//   - rows: the listing.
//   - offset: how many rows come before the page.
//   - limit: the most rows on the page.
//
// Returns:
//   - []Row: a copy of the page's rows, which is empty past the end.
func paged[Row any](rows []Row, offset, limit int) []Row {
	offset = min(offset, len(rows))

	return append([]Row{}, rows[offset:min(offset+limit, len(rows))]...)
}

// newLibrary returns a server whose artists have 4 albums each, with 3 tracks to an album.
//
// Parameters:
//   - artists: how many artists.
//   - marker: what the server says of its library.
//
// Returns:
//   - *library: the server.
func newLibrary(artists int, marker string) *library {
	albums := albumsOf(artists)

	return &library{
		markerErr: nil, albumsErr: nil, tracksErr: nil, marker: marker, albums: albums, tracks: tracksOf(albums),
		unplayable: map[string]bool{},
		markers:    0, albumPages: 0, trackPages: 0, mu: sync.Mutex{}, uncounted: false, grows: false,
	}
}

// totals returns how many albums and tracks the copies of the test's source list.
//
// Parameters:
//   - t: the test.
//   - s: the mirror.
//
// Returns:
//   - albums: the albums, or -1 while the mirror has no copy of them.
//   - tracks: the tracks, or -1 while the mirror has no copy of them.
func totals(t *testing.T, s *Store) (albums, tracks int) {
	t.Helper()

	c := s.Catalog(source.Origin{Key: server})
	albums, tracks = -1, -1

	albumPage, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
	if !errors.Is(err, ErrNoCopy) {
		require.NoError(t, err)

		albums = albumPage.Total
	}

	trackPage, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackArtist})
	if !errors.Is(err, ErrNoCopy) {
		require.NoError(t, err)

		tracks = trackPage.Total
	}

	return albums, tracks
}

// refsOf returns the IDs of albums, in their order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the IDs.
func refsOf(albums []catalog.Album) []string {
	refs := make([]string, len(albums))
	for i := range albums {
		refs[i] = albums[i].Ref
	}

	return refs
}

// TestSync covers how little a sync asks of a server:
//   - the first one copies the albums and the tracks.
//   - while the server says its library is as it was, it asks nothing more.
//   - once the server says otherwise, it reads the albums again, and copies the tracks only when the
//     albums changed.
//   - albums last read a day ago are read again whatever the server says.
func TestSync(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	now := time.Unix(5000, 0)
	s.now = func() time.Time { return now }

	lib := newLibrary(3, "scan-1")
	ctx := t.Context()

	changed, err := s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, [3]int{1, 1, 1}, lib.asked())

	albums, tracks := totals(t, s)
	assert.Equal(t, 12, albums)
	assert.Equal(t, 36, tracks)

	state, err := s.State(ctx, source.Origin{Key: server}, Tracks)
	require.NoError(t, err)
	assert.Equal(t, "scan-1", state.Marker)

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, [3]int{2, 1, 1}, lib.asked(), "an unchanged library costs one request")

	lib.set(func(l *library) { l.marker = "scan-2" })

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed, "a scan that changed no album changes no listing")
	assert.Equal(t, [3]int{3, 2, 1}, lib.asked(), "the albums are read again, the tracks stay")

	lib.set(func(l *library) {
		l.marker = "scan-3"
		l.albums[0].Title = "Renamed"
		l.tracks = l.tracks[1:]
	})

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, [3]int{4, 3, 2}, lib.asked(), "a changed album copies the tracks again")

	_, tracks = totals(t, s)
	assert.Equal(t, 35, tracks)

	now = now.Add(25 * time.Hour)

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, [3]int{5, 4, 2}, lib.asked(), "the albums are read again after a day")

	lib.set(func(l *library) { l.marker = "" })

	_, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	_, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.Equal(t, [3]int{7, 6, 2}, lib.asked(), "a server that says nothing of its library has its albums read each time")
}

// TestSyncWritesChanges covers a server that says nothing of its library, whose albums are read at each sync. The
// copy is written again only when an album or their order differs. The tracks are copied again only when an album
// differs in more than its sort title, which no track keeps. Each sync records when it found the copy current.
func TestSyncWritesChanges(t *testing.T) {
	t.Parallel()

	// tests lists what changes on the server between two syncs, and what is written again.
	tests := map[string]struct {
		change func(l *library)
		albums bool
		tracks bool
	}{
		"nothing":           {change: func(*library) {}, albums: false, tracks: false},
		"the marker only":   {change: func(l *library) { l.marker = "scan-1" }, albums: false, tracks: false},
		"the order":         {change: func(l *library) { slices.Reverse(l.albums) }, albums: true, tracks: false},
		"a sort title":      {change: func(l *library) { l.albums[3].SortTitle = "Sorted" }, albums: true, tracks: false},
		"an ID":             {change: func(l *library) { l.albums[3].Ref = "other" }, albums: true, tracks: true},
		"a title":           {change: func(l *library) { l.albums[3].Title = "Renamed" }, albums: true, tracks: true},
		"an artist":         {change: func(l *library) { l.albums[3].Artist = "Renamed" }, albums: true, tracks: true},
		"an artist's ID":    {change: func(l *library) { l.albums[3].ArtistRef = "other" }, albums: true, tracks: true},
		"a genre":           {change: func(l *library) { l.albums[3].Genre = "Other" }, albums: true, tracks: true},
		"a year":            {change: func(l *library) { l.albums[3].Year++ }, albums: true, tracks: true},
		"a track count":     {change: func(l *library) { l.albums[3].Tracks++ }, albums: true, tracks: true},
		"a length":          {change: func(l *library) { l.albums[3].Duration += time.Second }, albums: true, tracks: true},
		"when it was added": {change: func(l *library) { l.albums[3].Added = time.Unix(9000, 0) }, albums: true, tracks: true},
		"an album less":     {change: func(l *library) { l.albums = l.albums[1:] }, albums: true, tracks: true},
		"every album":       {change: func(l *library) { l.albums = nil }, albums: true, tracks: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s, db := newStore(t)
			now := time.Unix(5000, 0)
			s.now = func() time.Time { return now }

			// written returns the generation of the copy of a listing, which each new copy raises.
			written := func(kind Kind) int64 {
				var gen int64

				require.NoError(t, db.Read().QueryRowContext(t.Context(), heldGen, server, string(kind)).Scan(&gen))

				return gen
			}

			lib := newLibrary(3, "")

			_, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
			require.NoError(t, err)

			albums, tracks := written(Albums), written(Tracks)
			now = now.Add(interval)

			lib.set(tt.change)

			changed, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
			require.NoError(t, err)
			assert.Equal(t, tt.albums, changed)
			assert.Equal(t, tt.albums, written(Albums) != albums)
			assert.Equal(t, tt.tracks, written(Tracks) != tracks)

			listed, err := s.Catalog(source.Origin{Key: server}).Albums(t.Context(), catalog.AlbumQuery{
				Limit: pageRows, Sort: catalog.SortAdded,
			})
			require.NoError(t, err)
			assert.Equal(t, refsOf(lib.albums), refsOf(listed.Items), "in the server's order of its newest albums")

			state, err := s.State(t.Context(), source.Origin{Key: server}, Albums)
			require.NoError(t, err)
			assert.Equal(t, now, state.Synced)
			assert.Equal(t, lib.marker, state.Marker)
		})
	}
}

// TestDigestOfSeparators covers albums whose text has the characters that end or escape a field of the digest. Albums
// that differ only in which field such text belongs to have different digests.
func TestDigestOfSeparators(t *testing.T) {
	t.Parallel()

	// tests lists two albums whose fields run together to the same text.
	tests := map[string]struct {
		one, other catalog.Album
	}{
		"title and artist": {
			one:   catalog.Album{Ref: "al-1", Title: "Blue\x1fJoni", Artist: "Mitchell"},
			other: catalog.Album{Ref: "al-1", Title: "Blue", Artist: "Joni\x1fMitchell"},
		},
		"an escaped separator": {
			one:   catalog.Album{Ref: "al-1", Title: "Blue\x1f"},
			other: catalog.Album{Ref: "al-1", Title: "Blue\x1e1"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.NotEqual(t, digestOf([]catalog.Album{tt.one}).content, digestOf([]catalog.Album{tt.other}).content)
		})
	}

	one := digestOf([]catalog.Album{{Ref: "al-1\x1fBlue", SortTitle: "Sorted"}})
	other := digestOf([]catalog.Album{{Ref: "al-1", SortTitle: "Blue\x1fSorted"}})
	assert.NotEqual(t, one.listing, other.listing, "ID and sort title")
}

// TestSyncPages covers a copy of listings longer than a page. It reads 500 rows at a time, up to
// the count a listing gives or to an empty page when it gives none.
//
// An album the server lists twice, because its listing grew during the copy, is kept once.
func TestSyncPages(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(300, "scan-1")
	lib.uncounted, lib.grows = true, true

	changed, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, [3]int{1, 3, 9}, lib.asked(), "1,200 albums in 3 pages, 3,600 tracks in 8 and an empty one")

	albums, tracks := totals(t, s)
	assert.Equal(t, 1200, albums, "the album listed again after the listing grew is kept once")
	assert.Equal(t, 3600, tracks)
}

// TestSyncUnplayable covers a server that cannot play the 500 tracks of its second page. The copy leaves them
// out and goes on to the tracks after them.
func TestSyncUnplayable(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(100, "scan-1")
	lib.uncounted = true

	for _, track := range lib.tracks[pageRows : 2*pageRows] {
		lib.unplayable[track.Ref] = true
	}

	_, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
	require.NoError(t, err)

	_, tracks := totals(t, s)
	assert.Equal(t, 700, tracks, "1,200 tracks without the 500 of the second page")
}

// TestSyncWithoutIDs covers a server that lists 1,001 tracks in a row without an ID, which fill its second and
// third pages. The copy leaves them out and goes on to the tracks after them.
func TestSyncWithoutIDs(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(150, "scan-1")
	lib.uncounted = true

	for i := pageRows - 1; i < 3*pageRows; i++ {
		lib.tracks[i].Ref = ""
	}

	_, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
	require.NoError(t, err)

	_, tracks := totals(t, s)
	assert.Equal(t, 799, tracks, "1,800 tracks without the 1,001 that have no ID")
}

// TestSyncWithoutTracks covers a server that lists no tracks. The mirror copies its albums and
// keeps no copy of its tracks, and a later sync changes nothing.
func TestSyncWithoutTracks(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(2, "scan-1")
	lib.tracksErr = source.ErrNoTrackListing

	changed, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)

	albums, tracks := totals(t, s)
	assert.Equal(t, 8, albums)
	assert.Equal(t, -1, tracks)

	changed, err = s.Sync(t.Context(), source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)

	require.NoError(t, s.Resync(t.Context(), source.Origin{Key: server}, lib))

	_, tracks = totals(t, s)
	assert.Equal(t, -1, tracks)
}

// TestSyncFailures covers the copies that fail, for which the listings read the copies before them:
//   - a server that scans its library, or cannot be reached, is asked nothing more.
//   - an album copy that fails part way leaves the albums as they were.
//   - a track copy that fails leaves the tracks as they were beside the new albums.
func TestSyncFailures(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(300, "scan-1")
	ctx := t.Context()

	lib.markerErr = source.ErrLibraryBusy

	_, err := s.Sync(ctx, source.Origin{Key: server}, lib)
	require.ErrorIs(t, err, source.ErrLibraryBusy)
	require.ErrorIs(t, s.Resync(ctx, source.Origin{Key: server}, lib), source.ErrLibraryBusy)
	assert.Equal(t, [3]int{2, 0, 0}, lib.asked())

	lib.set(func(l *library) { l.markerErr = nil })

	_, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)

	lib.set(func(l *library) {
		l.marker, l.albumsErr = "scan-2", errDown
		l.albums = l.albums[:900]
	})

	changed, err := s.Sync(ctx, source.Origin{Key: server}, lib)
	require.ErrorIs(t, err, errDown)
	assert.False(t, changed)
	require.ErrorIs(t, s.Resync(ctx, source.Origin{Key: server}, lib), errDown)

	albums, tracks := totals(t, s)
	assert.Equal(t, 1200, albums, "the albums stay as the last whole copy had them")
	assert.Equal(t, 3600, tracks)

	lib.set(func(l *library) { l.albumsErr, l.tracksErr = nil, errDown })

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.ErrorIs(t, err, errDown)
	assert.True(t, changed, "the albums changed before the tracks failed")

	albums, tracks = totals(t, s)
	assert.Equal(t, 900, albums)
	assert.Equal(t, 3600, tracks, "the tracks stay as the last whole copy had them")

	lib.set(func(l *library) { l.tracksErr = nil })

	changed, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed, "the tracks are copied once the server answers, beside the albums already copied")
}

// TestResync covers a copy made whatever the server says, which reads the albums and the tracks
// again though the server says its library is as it was.
func TestResync(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(3, "scan-1")
	ctx := t.Context()

	_, err := s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)

	lib.set(func(l *library) { l.tracks[0].Title = "Retagged" })

	require.NoError(t, s.Resync(ctx, source.Origin{Key: server}, lib))
	assert.Equal(t, [3]int{2, 2, 2}, lib.asked())

	page, err := s.Catalog(source.Origin{Key: server}).Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	assert.Equal(t, "Retagged", page.Items[0].Title)
}
