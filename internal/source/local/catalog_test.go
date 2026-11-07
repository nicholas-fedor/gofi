// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestCatalogAlbums covers paging through the local albums:
//   - the order by latest change, with ties broken by title.
//   - the listing's total on every page.
//   - short and empty pages at and past the end.
//   - one artist's albums, whether its tags name it as album artist or track artist.
func TestCatalogAlbums(t *testing.T) {
	t.Parallel()

	catalog := fixtureCatalog(t)

	// tests lists each query, the titles of the page it should return and the listing's total.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to ask for.
		query media.AlbumQuery
		// want lists the titles of the page, in order.
		want []string
		// total is the size of the whole listing.
		total int
	}{
		{
			name:  "whole listing",
			query: media.AlbumQuery{Artist: "", Offset: 0, Limit: 100},
			want: []string{
				"Mezzanine", "Blue Lines", "Protection", "THE BOOK", "First Love", "Homogenic", "Demos",
			},
			total: 7,
		},
		{
			name:  "first page",
			query: media.AlbumQuery{Artist: "", Offset: 0, Limit: 3},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 7,
		},
		{
			name:  "middle page",
			query: media.AlbumQuery{Artist: "", Offset: 3, Limit: 3},
			want:  []string{"THE BOOK", "First Love", "Homogenic"},
			total: 7,
		},
		{
			name:  "short last page",
			query: media.AlbumQuery{Artist: "", Offset: 6, Limit: 3},
			want:  []string{"Demos"},
			total: 7,
		},
		{
			name:  "offset at the end",
			query: media.AlbumQuery{Artist: "", Offset: 7, Limit: 3},
			want:  nil,
			total: 7,
		},
		{
			name:  "offset past the end",
			query: media.AlbumQuery{Artist: "", Offset: 50, Limit: 3},
			want:  nil,
			total: 7,
		},
		{
			name:  "artist",
			query: media.AlbumQuery{Artist: "Massive Attack", Offset: 0, Limit: 100},
			want:  []string{"Mezzanine", "Blue Lines", "Protection"},
			total: 3,
		},
		{
			name:  "artist page",
			query: media.AlbumQuery{Artist: "Massive Attack", Offset: 1, Limit: 1},
			want:  []string{"Blue Lines"},
			total: 3,
		},
		{
			name:  "artist past the end",
			query: media.AlbumQuery{Artist: "Massive Attack", Offset: 5, Limit: 1},
			want:  nil,
			total: 3,
		},
		{
			name:  "artist named only by track artists",
			query: media.AlbumQuery{Artist: "Björk", Offset: 0, Limit: 10},
			want:  []string{"Homogenic"},
			total: 1,
		},
		{
			name:  "guest artist has no albums of its own",
			query: media.AlbumQuery{Artist: "Massive Attack feat. Elizabeth Fraser", Offset: 0, Limit: 10},
			want:  nil,
			total: 0,
		},
		{
			name:  "artist without albums",
			query: media.AlbumQuery{Artist: "Session Band", Offset: 0, Limit: 10},
			want:  nil,
			total: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := catalog.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, albumTitles(page.Items))
			assert.Equal(t, tt.total, page.Total)

			want := catalogAlbums()
			for _, album := range page.Items {
				assert.Equal(t, want[album.Title], album)
			}
		})
	}
}

// TestCatalogAlbumOverlong covers an album whose tracks add up past the longest Duration, about
// 292 years, as two files whose headers claim such lengths do. Its length is the longest
// Duration rather than one that wraps.
func TestCatalogAlbumOverlong(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	longest := time.Duration(math.MaxInt64).Milliseconds()
	insertRows(t, db, []indexRow{
		{path: "/music/Drone/Endless/01 One.flac", title: "One", artist: "Drone", album: "Endless", durationMS: longest},
		{path: "/music/Drone/Endless/02 Two.flac", title: "Two", artist: "Drone", album: "Endless", durationMS: longest},
	})

	page, err := NewCatalog(db, testKey).Albums(t.Context(), media.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, time.Duration(math.MaxInt64), page.Items[0].Duration)
}

// TestCatalogAlbumsBadQuery covers refusing a page that no listing has, before any query runs.
func TestCatalogAlbumsBadQuery(t *testing.T) {
	t.Parallel()

	catalog := fixtureCatalog(t)

	// tests lists each query that should be refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to ask for.
		query media.AlbumQuery
	}{
		{name: "negative offset", query: media.AlbumQuery{Artist: "", Offset: -1, Limit: 10}},
		{name: "zero limit", query: media.AlbumQuery{Artist: "", Offset: 0, Limit: 0}},
		{name: "negative limit", query: media.AlbumQuery{Artist: "Björk", Offset: 0, Limit: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := catalog.Albums(t.Context(), tt.query)
			require.ErrorIs(t, err, ErrBadAlbumQuery)
			assert.Empty(t, page.Items)
		})
	}
}

// TestCatalogAlbumTracks covers listing an album's tracks by disc, track number and path. It
// covers albums filed under an album artist, a track artist or no artist. It also covers refs
// that match no local album.
func TestCatalogAlbumTracks(t *testing.T) {
	t.Parallel()

	catalog := fixtureCatalog(t)

	// tests lists each album ref and the refs of the tracks it should list.
	tests := []struct {
		// name names the case.
		name string
		// ref is the album ref to list.
		ref string
		// want lists the track refs, in order.
		want []string
	}{
		{
			name: "discs, then track numbers",
			ref:  "Massive Attack\x1fMezzanine",
			want: []string{
				"/music/Massive Attack/Mezzanine/1-01 Angel.flac",
				"/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
				"/music/Massive Attack/Mezzanine/1-03 Teardrop.flac",
				"/music/Massive Attack/Mezzanine/2-01 Angel (Mad Professor Remix).flac",
			},
		},
		{
			name: "filed under the track artist",
			ref:  "Massive Attack\x1fBlue Lines",
			want: []string{
				"/music/Massive Attack/Blue Lines/01 Safe from Harm.flac",
				"/music/Massive Attack/Blue Lines/02 One Love.flac",
			},
		},
		{
			name: "no artist, ordered by path",
			ref:  "\x1fDemos",
			want: []string{"/music/Demos/a.wav", "/music/Demos/b.wav"},
		},
		{name: "unknown album", ref: "Nobody\x1fNothing", want: nil},
		{name: "another artist's title", ref: "YOASOBI\x1fMezzanine", want: nil},
		{name: "guest artist", ref: "Massive Attack feat. Elizabeth Fraser\x1fMezzanine", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks, err := catalog.AlbumTracks(t.Context(), tt.ref)
			require.NoError(t, err)
			assert.Equal(t, tt.want, trackRefs(tracks))
		})
	}
}

// TestCatalogAlbumTracksFields covers the tags a listed track carries:
//   - the catalog's key.
//   - the file path as the ref.
//   - the track's own artist rather than the album artist it is filed under.
//   - the ref of the album it is filed under.
//   - its genre, disc and track number.
//   - the format its header declares.
func TestCatalogAlbumTracksFields(t *testing.T) {
	t.Parallel()

	tracks, err := fixtureCatalog(t).AlbumTracks(t.Context(), "Massive Attack\x1fMezzanine")
	require.NoError(t, err)
	require.Len(t, tracks, 4)
	assert.Equal(t, media.Track{
		Source:   testKey,
		Ref:      "/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
		Title:    "Black Milk",
		Artist:   "Massive Attack feat. Elizabeth Fraser",
		Album:    "Mezzanine",
		AlbumRef: "Massive Attack\x1fMezzanine",
		Genre:    "Trip Hop",
		Format:   audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96_000},
		Year:     1998,
		Disc:     1,
		Number:   2,
		Duration: 380 * time.Second,
	}, tracks[1])
}

// TestCatalogAlbumTracksBadRef covers refusing refs that no listing returns: one without the
// separator and ones without a title.
func TestCatalogAlbumTracksBadRef(t *testing.T) {
	t.Parallel()

	catalog := fixtureCatalog(t)

	// tests lists each malformed ref.
	tests := []struct {
		// name names the case.
		name string
		// ref is the album ref to list.
		ref string
	}{
		{name: "no separator", ref: "Mezzanine"},
		{name: "empty", ref: ""},
		{name: "no title", ref: "Massive Attack\x1f"},
		{name: "separator only", ref: "\x1f"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks, err := catalog.AlbumTracks(t.Context(), tt.ref)
			require.ErrorIs(t, err, ErrBadAlbumRef)
			assert.Empty(t, tracks)
		})
	}
}

// TestCatalogClosedStore covers reporting a query failure from every catalog call rather than
// an empty result.
func TestCatalogClosedStore(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	catalog := NewCatalog(db, testKey)
	require.NoError(t, db.Close())

	// tests lists each call, made against the closed store.
	tests := []struct {
		// name names the case.
		name string
		// call makes the call and returns its error.
		call func(ctx context.Context) error
	}{
		{
			name: "albums",
			call: func(ctx context.Context) error {
				_, err := catalog.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 0, Limit: 10})

				return err
			},
		},
		{
			name: "album tracks",
			call: func(ctx context.Context) error {
				_, err := catalog.AlbumTracks(ctx, "Massive Attack\x1fMezzanine")

				return err
			},
		},
		{
			name: "search",
			call: func(ctx context.Context) error {
				_, err := catalog.Search(ctx, "mass", media.KindAll, 10)

				return err
			},
		},
		{
			name: "search CJK",
			call: func(ctx context.Context) error {
				_, err := catalog.Search(ctx, "夜に", media.KindAll, 10)

				return err
			},
		},
		{
			name: "count albums",
			call: func(ctx context.Context) error {
				filter, args := albumFilter("Björk")
				_, err := catalog.countAlbums(ctx, filter, args)

				return err
			},
		},
		{
			name: "search albums",
			call: func(ctx context.Context) error {
				find := ftsFinder([]string{"mass"}, 10)
				_, err := catalog.searchAlbums(ctx, &find)

				return err
			},
		},
		{
			name: "search tracks",
			call: func(ctx context.Context) error {
				find := likeFinder([]string{"夜に"}, 10)
				_, err := catalog.searchTracks(ctx, &find)

				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.call(t.Context())
			require.Error(t, err)
			require.NotErrorIs(t, err, ErrBadAlbumQuery)
			require.NotErrorIs(t, err, ErrBadAlbumRef)
		})
	}
}

// TestCodecName covers naming a track's codec in upper case when its header named none. It also
// covers naming the files that ffmpeg decodes, or whose codec is unknown, by their extensions.
// Their decoder's name says nothing about the file.
func TestCodecName(t *testing.T) {
	t.Parallel()

	// tests lists each indexed codec and path, and the name it should give.
	tests := []struct {
		// name names the case.
		name string
		// codec is the codec the index holds.
		codec string
		// path is the file path.
		path string
		// want is the name.
		want string
	}{
		{name: "decoded codec", codec: "vorbis", path: "/music/a.ogg", want: "VORBIS"},
		{name: "ffmpeg file", codec: "ffmpeg", path: "/music/a.m4a", want: "M4A"},
		{name: "unknown codec", codec: "unknown", path: "/music/a.Opus", want: "OPUS"},
		{name: "no extension", codec: "ffmpeg", path: "/music/a", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, codecName(&Track{Codec: tt.codec, Path: tt.path}))
		})
	}
}
