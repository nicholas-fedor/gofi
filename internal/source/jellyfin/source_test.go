// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// TestServerTrack covers an audio item becoming a listed track with its album item's ID as its
// album ref and its album artist item's ID as its artist ref. The track joins several artists and
// falls back to the album artist. Its codec comes from its container when it has no streams. An
// item without an ID cannot play.
func TestServerTrack(t *testing.T) {
	t.Parallel()

	server := &server{client: nil, userID: jellyfintest.CatalogUserID, key: serverKey}
	item := api.Item{
		ID: "j1", Name: "Teardrop", Album: "Mezzanine", AlbumID: "j7", AlbumArtist: "Massive Attack", Container: "mp3",
		Artists: []string{"Massive Attack", "Elizabeth Fraser"}, RunTimeTicks: 3290000000, IndexNumber: 3,
		ParentIndexNumber: 1, ProductionYear: 1998, AlbumArtists: []api.NameID{{ID: "a9", Name: "Massive Attack"}},
	}

	track, ok := server.track(&item)
	require.True(t, ok)
	assert.Equal(t, catalog.Track{
		Source: serverKey, Ref: "j1", Title: "Teardrop", Artist: "Massive Attack, Elizabeth Fraser", ArtistRef: "a9",
		Album: "Mezzanine", AlbumRef: "j7", Format: audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0},
		Year: 1998, Disc: 1,
		Number: 3, Duration: 329 * time.Second,
	}, track)

	item.Artists = nil
	track, _ = server.track(&item)
	assert.Equal(t, "Massive Attack", track.Artist)

	item.NormalizationGain = new(-4.25)
	track, _ = server.track(&item)
	assert.Equal(t, audio.Gain{TrackGain: -4.25, TrackGainKnown: true}, track.Gain,
		"a server without album gains gives the track gain alone")

	item.ID = ""
	_, ok = server.track(&item)
	assert.False(t, ok)
}

// TestServerDescribe covers what gofi source test asks of the server: that it runs Jellyfin
// and takes the token. A refused token fails the check.
func TestServerDescribe(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, jellyfintest.Catalog{Albums: 2}, jellyfintest.CatalogToken)
	ctx := t.Context()

	software, err := server.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindJellyfin, software)

	refused, _ := connected(t, jellyfintest.Catalog{Albums: 2}, "wrong")

	_, err = refused.Describe(ctx)
	require.ErrorIs(t, err, source.ErrSignIn)
	require.EqualError(t, err, "/System/Info: the server refused the user name, password or token")
}

// TestServerAlbums covers pages of the newest albums with the listing's total and an album
// artist's albums. It also covers the refusals. Each page costs at most one request.
func TestServerAlbums(t *testing.T) {
	t.Parallel()

	// tests lists each album page asked for and what the server should answer.
	tests := []struct {
		// name names the case.
		name string
		// wantErr is the error the page should fail with, or nil.
		wantErr error
		// want are the Refs of the albums on the page.
		want []string
		// query is the page asked for.
		query catalog.AlbumQuery
		// total is how many albums the listing holds.
		total int
		// calls is how many requests the page should cost.
		calls int
	}{
		{
			name: "first page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2},
			want: []string{"j0", "j1"}, total: 5, calls: 1,
		},
		{
			name: "short last page", query: catalog.AlbumQuery{Artist: "", Offset: 4, Limit: 2},
			want: []string{"j4"}, total: 5, calls: 1,
		},
		{
			name: "past the end", query: catalog.AlbumQuery{Artist: "", Offset: 9, Limit: 2},
			want: []string{}, total: 5, calls: 1,
		},
		{
			name: "album artist's albums", query: catalog.AlbumQuery{Artist: "r1", Offset: 0, Limit: 10},
			want: []string{"j2", "j3"}, total: 2, calls: 1,
		},
		{
			name: "page of an album artist's albums", query: catalog.AlbumQuery{Artist: "r1", Offset: 1, Limit: 10},
			want: []string{"j3"}, total: 2, calls: 1,
		},
		{
			name: "negative offset", query: catalog.AlbumQuery{Artist: "", Offset: -2, Limit: 2},
			wantErr: catalog.ErrBadAlbumQuery,
		},
		{
			name: "empty page", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 0},
			wantErr: catalog.ErrBadAlbumQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 5}, jellyfintest.CatalogToken)

			page, err := server.Albums(t.Context(), tt.query)
			assert.Equal(t, tt.calls, count.total())

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)
		})
	}
}

// TestServerAlbumsCarryKey covers an album item becoming an album that has the source key,
// its first genre and when the server added it. The album falls back to its artists when it
// has no album artist. It also covers a refused token.
func TestServerAlbumsCarryKey(t *testing.T) {
	t.Parallel()

	server, _ := connected(t, jellyfintest.Catalog{Albums: 1}, jellyfintest.CatalogToken)

	page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Album{{
		Source: serverKey, Ref: "j0", Title: "Album 0", Artist: "Artist 0", ArtistRef: "r0", Genre: "Trip Hop",
		Added: fakeAdded,
		Year:  2001, Tracks: 0, Duration: 2 * time.Minute,
	}}, page.Items)

	album := server.album(&api.Item{ID: "j9", Name: "Collab", Artists: []string{"A", "B"}})
	assert.Equal(t, "A, B", album.Artist)

	sorted := server.album(&api.Item{ID: "j8", Name: "The Wall", SortName: "wall"})
	assert.Equal(t, "wall", sorted.SortTitle, "the server's sort name")

	refused, _ := connected(t, jellyfintest.Catalog{Albums: 1}, "wrong")

	_, err = refused.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 1})
	require.ErrorIs(t, err, source.ErrSignIn)
	require.EqualError(t, err, "albums: /Items: the server refused the user name, password or token")
}

// TestServerAlbumsSorted covers each order of the whole listing and of one album artist's
// albums. It checks the SortBy and SortOrder each order sends. The server's order comes back
// unchanged with the listing's total. With 22 albums, names sort Album 10 before Album 2, and
// Artist 10 before Artist 2. A random listing is one sample that counts itself, and a page
// past it or a value that is not an order costs no request.
func TestServerAlbumsSorted(t *testing.T) {
	t.Parallel()

	// tests lists each page asked for, the order it sends and the albums it returns.
	tests := []struct {
		// name names the case.
		name string
		// sortBy and sortOrder are the parameters the server should see.
		sortBy, sortOrder string
		// want are the Refs of the albums on the page.
		want []string
		// query is the page asked for.
		query catalog.AlbumQuery
		// total is the listing's total the page should report.
		total int
	}{
		{
			name: "added", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortAdded},
			sortBy: "DateCreated,SortName", sortOrder: "Descending,Ascending",
			want: []string{"j0", "j1", "j2", "j3", "j4"}, total: 22,
		},
		{
			name: "name", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortName},
			sortBy: "SortName", sortOrder: "Ascending", want: []string{"j0", "j1", "j10", "j11", "j12"}, total: 22,
		},
		{
			name: "artist", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortArtist},
			sortBy: "AlbumArtist,SortName", sortOrder: "Ascending,Ascending",
			want: []string{"j0", "j1", "j2", "j3", "j20"}, total: 22,
		},
		{
			name: "year", query: catalog.AlbumQuery{Artist: "", Offset: 2, Limit: 3, Sort: catalog.SortYear},
			sortBy: "ProductionYear,SortName", sortOrder: "Ascending,Ascending",
			want: []string{"j10", "j11", "j12"}, total: 22,
		},
		{
			name: "plays", query: catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortPlays},
			sortBy: "PlayCount,SortName", sortOrder: "Descending,Ascending",
			want: []string{"j11", "j14", "j17", "j2", "j20"}, total: 22,
		},
		{
			name: "artist's albums by name", query: catalog.AlbumQuery{Artist: "r5", Offset: 0, Limit: 5, Sort: catalog.SortName},
			sortBy: "SortName", sortOrder: "Ascending", want: []string{"j10", "j11"}, total: 2,
		},
		{
			name: "artist's albums by plays", query: catalog.AlbumQuery{Artist: "r5", Offset: 0, Limit: 5, Sort: catalog.SortPlays},
			sortBy: "PlayCount,SortName", sortOrder: "Descending,Ascending", want: []string{"j11", "j10"}, total: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 22}, jellyfintest.CatalogToken)

			page, err := server.Albums(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, refs(page.Items))
			assert.Equal(t, tt.total, page.Total)

			sent := count.sent("/Items")
			require.Len(t, sent, 1)

			query, err := url.ParseQuery(sent[0])
			require.NoError(t, err)
			assert.Equal(t, []string{tt.sortBy, tt.sortOrder, tt.query.Artist}, []string{
				query.Get("SortBy"), query.Get("SortOrder"), query.Get("AlbumArtistIds"),
			})
		})
	}

	t.Run("random", func(t *testing.T) {
		t.Parallel()

		server, count := connected(t, jellyfintest.Catalog{Albums: 22}, jellyfintest.CatalogToken)

		page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 5, Sort: catalog.SortRandom})
		require.NoError(t, err)
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(refs(page.Items)))), 5, "no album twice")
		assert.Equal(t, 5, page.Total, "the sample counts itself, not the server's 22")

		sent := count.sent("/Items")
		require.Len(t, sent, 1)
		assert.Contains(t, sent[0], "SortBy=Random")
	})

	for _, sort := range []catalog.AlbumSort{catalog.SortRandom, catalog.AlbumSort(99)} {
		t.Run("no request/"+sort.String(), func(t *testing.T) {
			t.Parallel()

			server, count := connected(t, jellyfintest.Catalog{Albums: 22}, jellyfintest.CatalogToken)

			page, err := server.Albums(t.Context(), catalog.AlbumQuery{Artist: "", Offset: 5, Limit: 5, Sort: sort})
			assert.Zero(t, count.total())

			if sort != catalog.SortRandom {
				require.ErrorIs(t, err, catalog.ErrUnsupportedSort)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, page.Items)
			assert.Equal(t, catalog.TotalUnknown, page.Total)
		})
	}
}

// TestServerAlbumTracks covers an album's tracks becoming tracks keyed by item ID. They have
// the source key, their album's ID and their disc and track numbers. They also have their
// genre, the format from their streams and normalization gains. It also covers an album the
// server does not have and an empty album ID that sends no request. An item without an ID is
// left out.
func TestServerAlbumTracks(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)
	ctx := t.Context()

	tracks, err := server.AlbumTracks(ctx, "j1")
	require.NoError(t, err)
	assert.Equal(t, []catalog.Track{
		{
			Source: serverKey, Ref: "t1-1", Title: "Song 1-1", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "j1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2001, Disc: 1, Number: 1, Duration: time.Minute,
		},
		{
			Source: serverKey, Ref: "t1-2", Title: "Song 1-2", Artist: "Artist 0", Album: "Album 1",
			AlbumRef: "j1", Genre: "Trip Hop", Format: fakeFormat, Gain: fakeGain, Year: 2001, Disc: 1, Number: 2, Duration: time.Minute,
		},
	}, tracks)

	_, err = server.AlbumTracks(ctx, "j9")
	require.ErrorIs(t, err, api.ErrNotFound)

	_, err = server.AlbumTracks(ctx, "")
	require.ErrorIs(t, err, api.ErrNotFound)
	assert.Equal(t, 2, count.total(), "an empty album ID sends no request")

	_, ok := server.track(&api.Item{ID: "", Name: "Untitled"})
	assert.False(t, ok, "an item without an ID cannot be opened")
}

// TestServerArtist covers an artist item becoming a listed artist with the album count the
// server sends, which is 0 when it sends none.
func TestServerArtist(t *testing.T) {
	t.Parallel()

	server := &server{client: nil, userID: jellyfintest.CatalogUserID, key: serverKey}

	assert.Equal(t, catalog.Artist{Source: serverKey, Ref: "r1", Name: "Portishead", Albums: 3},
		server.artist(&api.Item{ID: "r1", Name: "Portishead", AlbumCount: 3}))
	assert.Equal(t, catalog.Artist{Source: serverKey, Ref: "r1", Name: "Portishead", Albums: 0},
		server.artist(&api.Item{ID: "r1", Name: "Portishead"}))
}

// TestSourceOpen covers a song streaming through the universal endpoint as a format gofi
// decodes, and a stream in a format it cannot.
func TestSourceOpen(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, api.StreamContainers, query.Get("Container"))
		assert.Equal(t, jellyfintest.ServerDevice, query.Get("DeviceId"))

		switch r.URL.Path {
		case "/Audio/s1/universal":
			w.Header().Set("Content-Type", "audio/flac")
			_, _ = w.Write([]byte("fLaC"))
		case "/Audio/s2/universal":
			w.Header().Set("Content-Type", "audio/midi")
			_, _ = w.Write([]byte("midi"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	source := sourceOf(t, server.URL, httpx.NewClient())

	stream, err := source.Open(t.Context(), "s1")
	require.NoError(t, err)

	body, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())
	assert.Equal(t, "fLaC", string(body))
	assert.Equal(t, audio.CodecFLAC, stream.Codec)

	_, err = source.Open(t.Context(), "s2")
	require.ErrorIs(t, err, errUnknownFormat)

	_, err = source.Open(t.Context(), "s3")
	require.ErrorIs(t, err, api.ErrNotFound)
}

// TestSourceFFmpegFormats covers the formats the server sends as they are. For a server opened
// with ffmpeg installed, they include those ffmpeg decodes, such as WavPack. Otherwise they are
// those gofi decodes alone.
func TestSourceFFmpegFormats(t *testing.T) {
	t.Parallel()

	var (
		mu         sync.Mutex
		containers []string
	)

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		containers = append(containers, r.URL.Query().Get("Container"))
		mu.Unlock()

		w.Header().Set("Content-Type", "audio/x-wavpack")
		_, _ = w.Write([]byte("wvpk"))
	})
	plain := sourceOf(t, server.URL, httpx.NewClient())

	for _, src := range []*player{
		{client: plain.client, userID: jellyfintest.CatalogUserID, containers: api.FFmpegContainers}, plain,
	} {
		stream, err := src.Open(t.Context(), "s1")
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())
		assert.Equal(t, audio.CodecWavPack, stream.Codec)
	}

	mu.Lock()
	defer mu.Unlock()

	assert.Equal(t, []string{api.FFmpegContainers, api.StreamContainers}, containers)
}

// TestServerMarker covers what the server says of its library: how many albums and tracks it
// holds with the newest of each, in two requests. Another album changes it, and a refused token
// fails it.
func TestServerMarker(t *testing.T) {
	t.Parallel()

	server, count := connected(t, jellyfintest.Catalog{Albums: 2}, jellyfintest.CatalogToken)
	ctx := t.Context()

	marker, err := server.Marker(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, count.total())

	again, err := server.Marker(ctx)
	require.NoError(t, err)
	assert.Equal(t, marker, again)

	grown, _ := connected(t, jellyfintest.Catalog{Albums: 3}, jellyfintest.CatalogToken)

	more, err := grown.Marker(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, marker, more)

	refused, _ := connected(t, jellyfintest.Catalog{Albums: 2}, "wrong")

	_, err = refused.Marker(ctx)
	require.ErrorIs(t, err, source.ErrSignIn)
}
