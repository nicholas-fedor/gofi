// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// fakeAlbums returns the fake library's albums, the most recently added first. Massive Attack
// is the album artist of three of them.
//
// Returns:
//   - []Item: the albums.
func fakeAlbums() []Item {
	massive := []NameID{{ID: "ar1", Name: "Massive Attack"}}
	portishead := []NameID{{ID: "ar2", Name: "Portishead"}}

	return []Item{
		{ID: "al1", Name: "Heligoland", AlbumArtists: massive},
		{ID: "al2", Name: "Third", AlbumArtists: portishead},
		{ID: "al3", Name: "Mezzanine", AlbumArtists: massive},
		{ID: "al4", Name: "Dummy", AlbumArtists: portishead},
		{ID: "al5", Name: "Blue Lines", AlbumArtists: massive},
	}
}

// albumLibrary serves albums the way Jellyfin pages a listing. It filters them by
// AlbumArtistIds when the request has it. It cuts them by StartIndex and Limit and counts them
// in TotalRecordCount before the cut. It checks the parameters every album listing sends.
//
// Parameters:
//   - t: the test.
//   - albums: the library's albums, the most recently added first.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func albumLibrary(t *testing.T, albums []Item) *httptest.Server {
	t.Helper()

	return fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		assert.Equal(t, "/Items", r.URL.Path)
		assert.Equal(t, testUserID, query.Get("userId"))
		assert.Equal(t, typeAlbum, query.Get("IncludeItemTypes"))
		assert.Equal(t, "true", query.Get("Recursive"))
		assert.Equal(t, "DateCreated,SortName", query.Get("SortBy"))
		assert.Equal(t, "Descending,Ascending", query.Get("SortOrder"))
		assert.Equal(t, "Genres,DateCreated", query.Get("Fields"),
			"the child count counts disc folders, so it is not asked for")
		assert.Equal(t, "true", query.Get("EnableTotalRecordCount"))
		assert.Equal(t, "false", query.Get("EnableImages"))
		assert.Equal(t, "false", query.Get("EnableUserData"))

		listing := albums

		if query.Has("AlbumArtistIds") {
			artist := query.Get("AlbumArtistIds")

			listing = slices.DeleteFunc(slices.Clone(albums), func(album Item) bool {
				return !slices.ContainsFunc(album.AlbumArtists, func(pair NameID) bool { return pair.ID == artist })
			})
		}

		start, err := strconv.Atoi(query.Get("StartIndex"))
		assert.NoError(t, err)

		limit, err := strconv.Atoi(query.Get("Limit"))
		assert.NoError(t, err)

		page := listing[min(start, len(listing)):min(start+limit, len(listing))]

		body, _ := json.Marshal(itemsResult{Items: page, TotalRecordCount: len(listing)})
		_, _ = w.Write(body)
	})
}

// TestAlbums covers paging through the album listing, alone and filtered by album artist. It
// covers full pages, the short page that ends the listing and a page past the end. The total
// always counts the whole listing, whatever page was asked for.
func TestAlbums(t *testing.T) {
	t.Parallel()

	client := newClient(t, albumLibrary(t, fakeAlbums()), testToken)

	// tests lists each page of the listing, with or without an album artist.
	tests := []struct {
		// name names the case.
		name string
		// artistID is the album artist to filter by, or "" for every album.
		artistID string
		// want are the IDs of the albums on the page.
		want []string
		// offset is how many albums come before the page.
		offset int
		// limit is the most albums the page holds.
		limit int
		// total is how many albums the whole listing holds.
		total int
	}{
		{name: "first page", want: []string{"al1", "al2"}, offset: 0, limit: 2, total: 5},
		{name: "next page", want: []string{"al3", "al4"}, offset: 2, limit: 2, total: 5},
		{name: "short last page", want: []string{"al5"}, offset: 4, limit: 2, total: 5},
		{name: "past the end", want: []string{}, offset: 9, limit: 2, total: 5},
		{name: "artist", artistID: "ar1", want: []string{"al1", "al3"}, offset: 0, limit: 2, total: 3},
		{name: "artist last page", artistID: "ar1", want: []string{"al5"}, offset: 2, limit: 2, total: 3},
		{name: "unknown artist", artistID: "ar9", want: []string{}, offset: 0, limit: 2, total: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			albums, total, err := client.Albums(t.Context(), testUserID, catalog.AlbumQuery{
				Artist: tt.artistID, Offset: tt.offset, Limit: tt.limit, Sort: catalog.SortAdded,
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, ids(albums))
			assert.Equal(t, tt.total, total)
		})
	}
}

// TestAlbumsDecode covers an album as Jellyfin sends it: its album artists with their IDs, its
// child count and the length of all its tracks.
func TestAlbumsDecode(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[{"Name":"Mezzanine","ServerId":"srv1","Id":"al3",
			"DateCreated":"2024-05-01T10:00:00.0000000Z","RunTimeTicks":38510000000,"ProductionYear":1998,
			"IsFolder":true,"Type":"MusicAlbum","Artists":["Massive Attack"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"}],"AlbumArtist":"Massive Attack",
			"AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],"LocationType":"FileSystem"}],
			"TotalRecordCount":1,"StartIndex":0}`)
	})

	albums, total, err := newClient(t, server, testToken).Albums(t.Context(), testUserID, catalog.AlbumQuery{
		Artist: "", Offset: 0, Limit: 100, Sort: catalog.SortAdded,
	})
	require.NoError(t, err)
	require.Len(t, albums, 1)
	assert.Equal(t, 1, total)

	album := albums[0]
	assert.Equal(t, "Mezzanine", album.Name)
	assert.Equal(t, "Massive Attack", album.AlbumArtist)
	assert.Equal(t, []NameID{{ID: "ar1", Name: "Massive Attack"}}, album.AlbumArtists)
	assert.Equal(t, 1998, album.ProductionYear)
	assert.Equal(t, 3851*time.Second, album.Length())
}

// TestAlbumsSorts covers the SortBy and SortOrder each album order sends, for every album and
// for one album artist. SortName breaks every tie but the random order's. The server sorts an
// album artist's albums too. The paging and the other parameters stay as the default order
// sends them. A value that names no order is refused before any request.
func TestAlbumsSorts(t *testing.T) {
	t.Parallel()

	// tests lists each order and the parameters it should send.
	tests := []struct {
		// sortBy and sortOrder are the parameters the server should see.
		sortBy, sortOrder string
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, sortBy: "DateCreated,SortName", sortOrder: "Descending,Ascending"},
		{sort: catalog.SortName, sortBy: "SortName", sortOrder: "Ascending"},
		{sort: catalog.SortArtist, sortBy: "AlbumArtist,SortName", sortOrder: "Ascending,Ascending"},
		{sort: catalog.SortYear, sortBy: "ProductionYear,SortName", sortOrder: "Ascending,Ascending"},
		{sort: catalog.SortPlays, sortBy: "PlayCount,SortName", sortOrder: "Descending,Ascending"},
		{sort: catalog.SortRandom, sortBy: "Random", sortOrder: "Ascending"},
	}

	for _, tt := range tests {
		for _, artist := range []string{"", "ar1"} {
			t.Run(tt.sort.String()+"/"+artist, func(t *testing.T) {
				t.Parallel()

				server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
					query := r.URL.Query()
					assert.Equal(t, tt.sortBy, query.Get("SortBy"))
					assert.Equal(t, tt.sortOrder, query.Get("SortOrder"))
					assert.Equal(t, artist, query.Get("AlbumArtistIds"))
					assert.Equal(t, []string{"4", "2", "true", typeAlbum}, []string{
						query.Get("StartIndex"), query.Get("Limit"), query.Get("EnableTotalRecordCount"),
						query.Get("IncludeItemTypes"),
					})
					writeJSON(w, `{"Items":[{"Id":"al3","Name":"Mezzanine"}],"TotalRecordCount":5}`)
				})

				albums, total, err := newClient(t, server, testToken).Albums(t.Context(), testUserID,
					catalog.AlbumQuery{Artist: artist, Offset: 4, Limit: 2, Sort: tt.sort})
				require.NoError(t, err)
				assert.Equal(t, []string{"al3"}, ids(albums))
				assert.Equal(t, 5, total)
			})
		}
	}

	t.Run("unknown order", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			writeJSON(w, `{"Items":[],"TotalRecordCount":0}`)
		})

		albums, total, err := newClient(t, server, testToken).Albums(t.Context(), testUserID,
			catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2, Sort: catalog.AlbumSort(99)})
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
		assert.Nil(t, albums)
		assert.Zero(t, total)
		assert.Zero(t, calls.Load())
	})
}

// TestAlbumTracks covers listing an album's tracks through every folder below it in disc and
// track order. Each track carries its numbers and artists.
func TestAlbumTracks(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		assert.Equal(t, "/Items", r.URL.Path)
		assert.Equal(t, testUserID, query.Get("userId"))
		assert.Equal(t, "al3", query.Get("ParentId"))
		assert.Equal(t, typeAudio, query.Get("IncludeItemTypes"))
		assert.Equal(t, "true", query.Get("Recursive"))
		assert.Equal(t, "ParentIndexNumber,IndexNumber,SortName", query.Get("SortBy"))
		assert.False(t, query.Has("SortOrder"))
		assert.Equal(t, "false", query.Get("EnableTotalRecordCount"))
		assert.False(t, query.Has("Limit"))
		assert.Equal(t, "Genres,MediaStreams", query.Get("Fields"))

		writeJSON(w, `{"Items":[
			{"Name":"Angel","Id":"s1","RunTimeTicks":3790000000,"ProductionYear":1998,"IndexNumber":1,
			"ParentIndexNumber":1,"Type":"Audio","Artists":["Massive Attack"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"}],"Album":"Mezzanine","AlbumId":"al3",
			"AlbumArtist":"Massive Attack","AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],
			"Container":"flac","Genres":["Trip Hop","Electronic"],"MediaStreams":[
				{"Type":"Lyric","Codec":"lrc"},
				{"Type":"Audio","Codec":"flac","BitDepth":16,"SampleRate":44100,"BitRate":1010626,"Channels":2}]},
			{"Name":"Teardrop","Id":"s3","RunTimeTicks":3290000000,"IndexNumber":3,"ParentIndexNumber":1,
			"Type":"Audio","Artists":["Massive Attack","Elizabeth Fraser"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"},{"Name":"Elizabeth Fraser","Id":"ar7"}],
			"Album":"Mezzanine","AlbumArtist":"Massive Attack","Container":"flac"}
			],"TotalRecordCount":2}`)
	})

	tracks, err := newClient(t, server, testToken).AlbumTracks(t.Context(), testUserID, "al3")
	require.NoError(t, err)
	assert.Equal(t, []string{"s1", "s3"}, ids(tracks))

	angel := tracks[0]
	assert.Equal(t, "Angel", angel.Name)
	assert.Equal(t, "Mezzanine", angel.Album)
	assert.Equal(t, "al3", angel.AlbumID)
	assert.Empty(t, tracks[1].AlbumID, "a track the server lists without its album has no album ID")
	assert.Equal(t, 1, angel.IndexNumber)
	assert.Equal(t, 1, angel.ParentIndexNumber)
	assert.Equal(t, 379*time.Second, angel.Length())
	assert.Equal(t, []string{"Trip Hop", "Electronic"}, angel.Genres)
	assert.Equal(t, MediaStream{Type: "Audio", Codec: "flac", BitDepth: 16, SampleRate: 44100, BitRate: 1010626},
		angel.AudioStream())
	assert.Equal(t, 1011, angel.Kbps())
	assert.Zero(t, tracks[1].Kbps(), "a track listed without its streams has no bitrate")

	assert.Equal(t, []NameID{{ID: "ar1", Name: "Massive Attack"}, {ID: "ar7", Name: "Elizabeth Fraser"}},
		tracks[1].ArtistItems)
}

// TestBrowseErrors covers the failures album and track listings report, each naming its
// listing. They are a refused token, a server error, an item ID the server rejects, a body that
// is not JSON and a context that has ended. The errors never carry the token.
func TestBrowseErrors(t *testing.T) {
	t.Parallel()

	// tests lists each way the server, or the caller's context, fails the listings.
	tests := []struct {
		// want is the error both listings should wrap.
		want error
		// answer writes the server's response.
		answer func(w http.ResponseWriter)
		// name names the case.
		name string
		// token is the access token the client sends.
		token string
		// canceled is whether the context ends before the listings start.
		canceled bool
	}{
		{
			want: ErrBadCredentials, answer: answerEmpty, name: "refused token", token: "wrong", canceled: false,
		},
		{
			want: ErrBadResponse, name: "server error", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		},
		{
			want: ErrBadResponse, name: "rejected ID", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { http.Error(w, "Invalid parent id", http.StatusBadRequest) },
		},
		{
			want: ErrBadResponse, name: "not JSON", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) },
		},
		{
			want: context.Canceled, answer: answerEmpty, name: "canceled", token: testToken, canceled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) { tt.answer(w) })
			client := newClient(t, server, tt.token)

			ctx, cancel := context.WithCancel(t.Context())
			if tt.canceled {
				cancel()
			}

			defer cancel()

			_, _, err := client.Albums(ctx, testUserID, catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 100, Sort: catalog.SortAdded})
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "albums: ")
			assert.NotContains(t, err.Error(), testToken)

			_, err = client.AlbumTracks(ctx, testUserID, "al3")
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "album tracks: ")
			assert.NotContains(t, err.Error(), testToken)
		})
	}
}

// TestAlbumTracksEmptyID covers an empty album ID failing before any request, because the
// server would read a missing parent as the whole library and list every track in it.
func TestAlbumTracksEmptyID(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		answerEmpty(w)
	})

	tracks, err := newClient(t, server, testToken).AlbumTracks(t.Context(), testUserID, "")
	require.ErrorIs(t, err, ErrNotFound)
	assert.Nil(t, tracks)
	assert.Zero(t, calls.Load())
}

// answerEmpty answers with an empty listing.
//
// Parameters:
//   - w: the response.
func answerEmpty(w http.ResponseWriter) {
	writeJSON(w, `{"Items":[],"TotalRecordCount":0}`)
}
