// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"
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

	c := s.Catalog(Origin{Key: server})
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

// TestSync covers how little a sync asks of a server:
//   - the first one copies the albums and the tracks.
//   - while the server says its library is as it was, it asks nothing more.
//   - once the server says otherwise, it copies the albums again, and the tracks only when the
//     albums changed.
//   - an album copy a day old is made again whatever the server says.
func TestSync(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	now := time.Unix(5000, 0)
	s.now = func() time.Time { return now }

	lib := newLibrary(3, "scan-1")
	ctx := t.Context()

	changed, err := s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, [3]int{1, 1, 1}, lib.asked())

	albums, tracks := totals(t, s)
	assert.Equal(t, 12, albums)
	assert.Equal(t, 36, tracks)

	state, err := s.State(ctx, Origin{Key: server}, Tracks)
	require.NoError(t, err)
	assert.Equal(t, "scan-1", state.Marker)

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, [3]int{2, 1, 1}, lib.asked(), "an unchanged library costs one request")

	lib.set(func(l *library) { l.marker = "scan-2" })

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed, "a scan that changed no album changes no listing")
	assert.Equal(t, [3]int{3, 2, 1}, lib.asked(), "the albums are copied again, the tracks stay")

	lib.set(func(l *library) {
		l.marker = "scan-3"
		l.albums[0].Title = "Renamed"
		l.tracks = l.tracks[1:]
	})

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, [3]int{4, 3, 2}, lib.asked(), "a changed album copies the tracks again")

	_, tracks = totals(t, s)
	assert.Equal(t, 35, tracks)

	now = now.Add(25 * time.Hour)

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, [3]int{5, 4, 2}, lib.asked(), "a day-old album copy is made again")

	lib.set(func(l *library) { l.marker = "" })

	_, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	_, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.Equal(t, [3]int{7, 6, 2}, lib.asked(), "a server that says nothing of its library has its albums copied each time")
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

	changed, err := s.Sync(t.Context(), Origin{Key: server}, lib)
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

	_, err := s.Sync(t.Context(), Origin{Key: server}, lib)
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

	_, err := s.Sync(t.Context(), Origin{Key: server}, lib)
	require.NoError(t, err)

	_, tracks := totals(t, s)
	assert.Equal(t, 799, tracks, "1,800 tracks without the 1,001 that have no ID")
}

// TestTrackIdentity covers a track listed once without its file and once with it. Each has its own identity, so a copy
// that reads both keeps the playable one.
func TestTrackIdentity(t *testing.T) {
	t.Parallel()

	track := catalog.DatedTrack{Track: catalog.Track{Ref: "tr-1", Title: "One"}}
	assert.Equal(t, "tr-1", trackIdentity(&track))

	track.Unplayable = true
	assert.NotEqual(t, "tr-1", trackIdentity(&track))
}

// TestCopyPages covers a listing with pages that have no new row. One such page is passed over, since rows can
// move to later pages during a copy. A second one in a row fails the copy, since the server ignores the offset.
func TestCopyPages(t *testing.T) {
	t.Parallel()

	// tests lists the listings.
	tests := []struct {
		// wantErr is the failure of the copy, or nil.
		wantErr error
		// page returns the page of the listing at an offset.
		page func(offset int) []string
		// name names the case.
		name string
		// want are the rows handed on.
		want []string
		// total is the size the listing gives.
		total int
		// asked is how many pages are asked for.
		asked int
	}{
		{
			name: "one repeated page", want: []string{"a", "b", "c"}, total: catalog.TotalUnknown, asked: 4,
			page: func(offset int) []string { return paged([]string{"a", "b", "a", "b", "c"}, offset, 2) },
		},
		{
			name: "one repeated page with a size", want: []string{"a", "b", "c"}, total: 5, asked: 3,
			page: func(offset int) []string { return paged([]string{"a", "b", "a", "b", "c"}, offset, 2) },
		},
		{
			name: "the same page each time", want: []string{"a", "b"}, total: catalog.TotalUnknown, asked: 3,
			wantErr: errRepeats,
			page:    func(int) []string { return []string{"a", "b"} },
		},
		{
			name: "the same page up to the size", want: []string{"a", "b"}, total: 3, asked: 3,
			wantErr: errRepeats,
			page:    func(int) []string { return []string{"a", "b"} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				asked int
				kept  []string
			)

			err := copyPages(
				func(offset int) (catalog.Page[string], error) {
					asked++

					return catalog.Page[string]{Items: tt.page(offset), Total: tt.total}, nil
				},
				func(row *string) string { return *row },
				func(rows []string) error {
					kept = append(kept, rows...)

					return nil
				},
			)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, kept)
			assert.Equal(t, tt.asked, asked)
		})
	}
}

// TestSyncWithoutTracks covers a server that lists no tracks. The mirror copies its albums and
// keeps no copy of its tracks, and a later sync changes nothing.
func TestSyncWithoutTracks(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	lib := newLibrary(2, "scan-1")
	lib.tracksErr = source.ErrNoTrackListing

	changed, err := s.Sync(t.Context(), Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.True(t, changed)

	albums, tracks := totals(t, s)
	assert.Equal(t, 8, albums)
	assert.Equal(t, -1, tracks)

	changed, err = s.Sync(t.Context(), Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)

	require.NoError(t, s.Resync(t.Context(), Origin{Key: server}, lib))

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

	_, err := s.Sync(ctx, Origin{Key: server}, lib)
	require.ErrorIs(t, err, source.ErrLibraryBusy)
	require.ErrorIs(t, s.Resync(ctx, Origin{Key: server}, lib), source.ErrLibraryBusy)
	assert.Equal(t, [3]int{2, 0, 0}, lib.asked())

	lib.set(func(l *library) { l.markerErr = nil })

	_, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)

	lib.set(func(l *library) {
		l.marker, l.albumsErr = "scan-2", errDown
		l.albums = l.albums[:900]
	})

	changed, err := s.Sync(ctx, Origin{Key: server}, lib)
	require.ErrorIs(t, err, errDown)
	assert.False(t, changed)
	require.ErrorIs(t, s.Resync(ctx, Origin{Key: server}, lib), errDown)

	albums, tracks := totals(t, s)
	assert.Equal(t, 1200, albums, "the albums stay as the last whole copy had them")
	assert.Equal(t, 3600, tracks)

	lib.set(func(l *library) { l.albumsErr, l.tracksErr = nil, errDown })

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
	require.ErrorIs(t, err, errDown)
	assert.True(t, changed, "the albums changed before the tracks failed")

	albums, tracks = totals(t, s)
	assert.Equal(t, 900, albums)
	assert.Equal(t, 3600, tracks, "the tracks stay as the last whole copy had them")

	lib.set(func(l *library) { l.tracksErr = nil })

	changed, err = s.Sync(ctx, Origin{Key: server}, lib)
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

	_, err := s.Sync(ctx, Origin{Key: server}, lib)
	require.NoError(t, err)

	lib.set(func(l *library) { l.tracks[0].Title = "Retagged" })

	require.NoError(t, s.Resync(ctx, Origin{Key: server}, lib))
	assert.Equal(t, [3]int{2, 2, 2}, lib.asked())

	page, err := s.Catalog(Origin{Key: server}).Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 1, Sort: catalog.TrackTitle})
	require.NoError(t, err)
	assert.Equal(t, "Retagged", page.Items[0].Title)
}
