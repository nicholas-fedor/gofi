// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// mezzanineRefs returns the refs of the local tracks of Mezzanine in the small test index, in disc
// and track order.
//
// Returns:
//   - []string: the refs.
func mezzanineRefs() []string {
	return []string{
		"/music/Massive Attack/Mezzanine/1-01 Angel.flac",
		"/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
		"/music/Massive Attack/Mezzanine/1-03 Teardrop.flac",
		"/music/Massive Attack/Mezzanine/2-01 Angel (Mad Professor Remix).flac",
	}
}

// searchArtist returns an artist the catalog finds, with its album count.
//
// Parameters:
//   - name: the artist's name, which is also its Ref.
//   - albums: how many albums the artist has.
//
// Returns:
//   - catalog.Artist: the artist.
func searchArtist(name string, albums int) catalog.Artist {
	return catalog.Artist{Source: testKey, Ref: name, Name: name, Albums: albums}
}

// TestCatalogSearch covers Search over the small test index:
//   - prefix, multi-word, and case-blind matches.
//   - diacritic folding.
//   - the substring fallback for CJK text, with its wildcards escaped.
//   - which tags find each kind of result.
//   - artists without albums left out.
//   - album counts that cover every track of the album.
//   - FTS5 syntax in queries.
//   - blank queries.
func TestCatalogSearch(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)
	massiveAttack := append(mezzanineRefs(),
		"/music/Massive Attack/Protection/01 Protection.flac",
		"/music/Massive Attack/Blue Lines/01 Safe from Harm.flac",
		"/music/Massive Attack/Blue Lines/02 One Love.flac",
	)

	// tests lists each query and the results it should find.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// artists lists the artists, in order.
		artists []catalog.Artist
		// albums lists the album titles, in any order.
		albums []string
		// tracks lists the track refs, in any order.
		tracks []string
	}{
		{
			name:    "prefix",
			query:   "mass",
			artists: []catalog.Artist{searchArtist("Massive Attack", 3)},
			albums:  []string{"Mezzanine", "Blue Lines", "Protection"},
			tracks:  massiveAttack,
		},
		{
			name:    "every word, any case",
			query:   "ATTACK massive",
			artists: []catalog.Artist{searchArtist("Massive Attack", 3)},
			albums:  []string{"Mezzanine", "Blue Lines", "Protection"},
			tracks:  massiveAttack,
		},
		{
			name:    "diacritics fold",
			query:   "bjork",
			artists: []catalog.Artist{searchArtist("Björk", 1)},
			albums:  []string{"Homogenic"},
			tracks:  []string{"/music/Björk/Homogenic/02 Jóga.ogg"},
		},
		{
			name:   "title only finds tracks",
			query:  "joga",
			tracks: []string{"/music/Björk/Homogenic/02 Jóga.ogg"},
		},
		{
			name:   "album title",
			query:  "mezz",
			albums: []string{"Mezzanine"},
			tracks: mezzanineRefs(),
		},
		{
			name:   "guest artist finds the album, not an artist",
			query:  "elizabeth",
			albums: []string{"Mezzanine"},
			tracks: []string{"/music/Massive Attack/Mezzanine/1-02 Black Milk.flac"},
		},
		{
			name:   "words across tags",
			query:  "massive tear",
			tracks: []string{"/music/Massive Attack/Mezzanine/1-03 Teardrop.flac"},
		},
		{
			name:   "genre finds tracks",
			query:  "trip",
			tracks: mezzanineRefs(),
		},
		{
			name:   "artist without albums",
			query:  "session",
			tracks: []string{"/music/Loose/jam.flac"},
		},
		{
			name:   "FTS5 syntax is literal",
			query:  `"angel`,
			tracks: []string{mezzanineRefs()[0], mezzanineRefs()[3]},
		},
		{
			name:   "CJK title",
			query:  "夜に",
			tracks: []string{"/music/YOASOBI/THE BOOK/01 夜に駆ける.flac"},
		},
		{
			name:    "CJK artist",
			query:   "宇多田",
			artists: []catalog.Artist{searchArtist("宇多田ヒカル", 1)},
			albums:  []string{"First Love"},
			tracks:  []string{"/music/宇多田ヒカル/First Love/01 Automatic.flac"},
		},
		{
			name:   "CJK with a Latin word",
			query:  "駆け yoasobi",
			tracks: []string{"/music/YOASOBI/THE BOOK/01 夜に駆ける.flac"},
		},
		{
			name:  "CJK wildcards are literal",
			query: "夜%",
		},
		{
			name:  "punctuation only",
			query: "%",
		},
		{
			name:  "blank",
			query: "   ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := lib.Search(t.Context(), tt.query, catalog.KindAll, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.artists, res.Artists)
			assert.ElementsMatch(t, tt.albums, albumTitles(res.Albums))
			assert.ElementsMatch(t, tt.tracks, trackRefs(res.Tracks))

			want := catalogAlbums()
			for _, album := range res.Albums {
				assert.Equal(t, want[album.Title], album, "counts cover every track of the album")
			}

			for _, track := range res.Tracks {
				assert.Equal(t, testKey, track.Source)
			}
		})
	}
}

// TestCatalogSearchKind covers a search of one kind finding its matches as a search of every kind
// does, with the other kinds empty. It also covers [catalog.KindAll] returning the matches of each
// kind, and a blank query returning nothing.
func TestCatalogSearchKind(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	all, err := lib.Search(t.Context(), "massive", catalog.KindAll, 10)
	require.NoError(t, err)
	require.NotEmpty(t, all.Artists)
	require.NotEmpty(t, all.Albums)
	require.NotEmpty(t, all.Tracks)

	// tests lists each kind and query with the matches the search should find.
	tests := []struct {
		name, query string
		kind        catalog.Kind
		want        catalog.Results
	}{
		{name: "artists", query: "massive", kind: catalog.KindArtists, want: catalog.Results{Artists: all.Artists}},
		{name: "albums", query: "massive", kind: catalog.KindAlbums, want: catalog.Results{Albums: all.Albums}},
		{name: "tracks", query: "massive", kind: catalog.KindTracks, want: catalog.Results{Tracks: all.Tracks}},
		{name: "every kind", query: "massive", kind: catalog.KindAll, want: all},
		{name: "blank", query: "  ", kind: catalog.KindAlbums, want: catalog.Results{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := lib.Search(t.Context(), tt.query, tt.kind, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestCatalogSearchLimit covers the limit applying to each kind of result on its own, through the
// full-text index and the CJK substring fallback alike, and a limit below 1 finding nothing.
func TestCatalogSearchLimit(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	insertRows(t, db, []indexRow{
		{
			path: "/music/Alpha/Alpha Hits/01.flac", title: "Alpha One", artist: "Alpha",
			album: "Alpha Hits", albumArtist: "Alpha", mtime: 1,
		},
		{
			path: "/music/Alphaville/Forever Young/01.flac", title: "Alpha Two", artist: "Alphaville",
			album: "Forever Young", albumArtist: "Alphaville", mtime: 2,
		},
		{
			path: "/music/東京事変/教育/01.flac", title: "群青日和", artist: "東京事変", album: "教育",
			albumArtist: "東京事変", mtime: 3,
		},
		{
			path: "/music/東京スカパラダイスオーケストラ/東京ストーリー/01.flac", title: "東京ストーリー",
			artist: "東京スカパラダイスオーケストラ", album: "東京ストーリー",
			albumArtist: "東京スカパラダイスオーケストラ", mtime: 4,
		},
	})

	lib := NewCatalog(db, testKey)

	// tests lists each search and how many results of each kind it should find.
	tests := []struct {
		// name names the case.
		name string
		// query is the search text.
		query string
		// limit is the most results of each kind.
		limit int
		// want is how many artists, albums, and tracks the search should find.
		want int
	}{
		{name: "under the limit", query: "alpha", limit: 10, want: 2},
		{name: "at the limit", query: "alpha", limit: 1, want: 1},
		{name: "CJK under the limit", query: "東京", limit: 10, want: 2},
		{name: "CJK at the limit", query: "東京", limit: 1, want: 1},
		{name: "zero", query: "alpha", limit: 0, want: 0},
		{name: "negative", query: "東京", limit: -1, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := lib.Search(t.Context(), tt.query, catalog.KindAll, tt.limit)
			require.NoError(t, err)
			assert.Len(t, res.Artists, tt.want)
			assert.Len(t, res.Albums, tt.want)
			assert.Len(t, res.Tracks, tt.want)
		})
	}
}

// TestCatalogSearchRanking covers the order of results:
//   - artists with more albums first.
//   - album title matches before albums found through their artist.
//   - title matches before tracks found through another tag.
func TestCatalogSearchRanking(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	insertRows(t, db, []indexRow{
		{
			path: "/music/BOC/Agents of Fortune/01 Reaper.flac", title: "(Don't Fear) The Reaper",
			artist: "Blue Öyster Cult", album: "Agents of Fortune", albumArtist: "Blue Öyster Cult",
			mtime: 1,
		},
		{
			path: "/music/BOC/Fire of Unknown Origin/01 Burnin.flac", title: "Burnin' for You",
			artist: "Blue Öyster Cult", album: "Fire of Unknown Origin", albumArtist: "Blue Öyster Cult",
			mtime: 1,
		},
		{
			path: "/music/Blue Nile/Hats/01 Lights.flac", title: "The Downtown Lights",
			artist: "The Blue Nile", album: "Hats", albumArtist: "The Blue Nile", mtime: 1,
		},
		{
			path: "/music/Joni Mitchell/Blue/01 River.flac", title: "River", artist: "Joni Mitchell",
			album: "Blue", albumArtist: "Joni Mitchell", mtime: 1,
		},
		{
			path: "/music/Joni Mitchell/Blue/02 Blue.flac", title: "Blue", artist: "Joni Mitchell",
			album: "Blue", albumArtist: "Joni Mitchell", mtime: 1,
		},
	})

	res, err := NewCatalog(db, testKey).Search(t.Context(), "blue", catalog.KindAll, 10)
	require.NoError(t, err)
	assert.Equal(t, []catalog.Artist{searchArtist("Blue Öyster Cult", 2), searchArtist("The Blue Nile", 1)},
		res.Artists, "the artist with more albums comes first, and Joni Mitchell is not named for the query")
	require.Len(t, res.Albums, 4)
	assert.Equal(t, "Blue", res.Albums[0].Title, "the album named for the query comes first")
	require.Len(t, res.Tracks, 5)
	assert.Equal(t, "Blue", res.Tracks[0].Title, "the track named for the query comes first")
}

// TestCatalogSearchRefs covers the refs a search returns opening what they name:
//   - an artist's ref lists its albums.
//   - an album's ref lists its tracks.
//   - a track's album ref lists the tracks of the album it is filed under, itself included.
func TestCatalogSearchRefs(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	res, err := lib.Search(t.Context(), "mass", catalog.KindAll, 10)
	require.NoError(t, err)
	require.Len(t, res.Artists, 1)

	page, err := lib.Albums(t.Context(), catalog.AlbumQuery{Artist: res.Artists[0].Ref, Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, res.Artists[0].Albums, page.Total)
	assert.ElementsMatch(t, albumTitles(res.Albums), albumTitles(page.Items))

	for _, album := range res.Albums {
		tracks, err := lib.AlbumTracks(t.Context(), album.Ref)
		require.NoError(t, err)
		assert.Len(t, tracks, album.Tracks, album.Title)
	}

	require.NotEmpty(t, res.Tracks)

	for _, track := range res.Tracks {
		tracks, err := lib.AlbumTracks(t.Context(), track.AlbumRef)
		require.NoError(t, err, track.Title)
		assert.Contains(t, tracks, track, track.Title)
	}
}

// TestCatalogSearchFormats covers the formats of the tracks a search finds:
//   - one whose header gave a bit depth.
//   - one whose codec has none.
//   - one recorded without a format, which falls back to its decoder's name.
func TestCatalogSearchFormats(t *testing.T) {
	t.Parallel()

	lib := fixtureCatalog(t)

	// tests lists each query, the track it finds first, and that track's format.
	tests := []struct {
		// query is the search text.
		query string
		// ref is the first track found.
		ref string
		// want is its format.
		want audio.Format
	}{
		{
			query: "black milk", ref: "/music/Massive Attack/Mezzanine/1-02 Black Milk.flac",
			want: audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96_000},
		},
		{
			query: "joga", ref: "/music/Björk/Homogenic/02 Jóga.ogg",
			want: audio.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 44_100},
		},
		{
			query: "jam", ref: "/music/Loose/jam.flac",
			want: audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()

			results, err := lib.Search(t.Context(), tt.query, catalog.KindAll, 10)
			require.NoError(t, err)
			require.NotEmpty(t, results.Tracks)
			assert.Equal(t, tt.ref, results.Tracks[0].Ref)
			assert.Equal(t, tt.want, results.Tracks[0].Format)
		})
	}
}

// TestCatalogCompilation covers a compilation whose files have no album artist, filed under one
// artist by its folder:
//   - it lists as one album, whose ref lists its tracks.
//   - its artist lists it, and the artists of its tracks have no page of their own.
//   - a search by its artist finds it, through the full-text index and in a script without words.
//   - each track shows its own artist, and its refs are those of the compilation.
func TestCatalogCompilation(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	insertRows(t, db, []indexRow{
		{
			path: "/music/Hits/1.flac", title: "Lola", artist: "The Kinks", album: "ヒット Hits",
			filedArtist: "Various Artists", trackNo: 1,
		},
		{
			path: "/music/Hits/2.flac", title: "Needles and Pins", artist: "The Searchers", album: "ヒット Hits",
			filedArtist: "Various Artists", trackNo: 2,
		},
	})

	lib := NewCatalog(db, testKey)

	const ref = "Various Artists\x1fヒット Hits"

	albums, err := lib.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, albums.Items, 1)
	assert.Equal(t, ref, albums.Items[0].Ref)
	assert.Equal(t, 2, albums.Items[0].Tracks)

	artists, err := lib.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	require.Len(t, artists.Items, 1)
	assert.Equal(t, "Various Artists", artists.Items[0].Name)

	tracks, err := lib.AlbumTracks(t.Context(), ref)
	require.NoError(t, err)
	require.Len(t, tracks, 2)
	assert.Equal(t, "The Kinks", tracks[0].Artist)
	assert.Equal(t, "Various Artists", tracks[0].ArtistRef)
	assert.Equal(t, ref, tracks[1].AlbumRef)

	for _, query := range []string{"various", "ヒット various"} {
		found, err := lib.Search(t.Context(), query, catalog.KindAll, 10)
		require.NoError(t, err)
		assert.Len(t, found.Albums, 1, query)
		assert.Len(t, found.Tracks, 2, query)
	}
}
