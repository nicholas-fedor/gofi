// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// fakeAlbums returns the fake library's albums, the most recently added first. Massive Attack is
// the album artist of three of them.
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

// albumLibrary serves albums the way Jellyfin pages a listing. It filters them by AlbumArtistIds
// when the request has it, counts them in TotalRecordCount, and then cuts them by StartIndex and
// Limit. It checks the parameters every album listing sends.
//
// Parameters:
//   - t: the test.
//   - albums: the library's albums, the most recently added first.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func albumLibrary(t *testing.T, albums []Item) *httptest.Server {
	t.Helper()

	return jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		assert.Equal(t, "/Items", r.URL.Path)
		assert.Equal(t, jellyfintest.CatalogUserID, query.Get("userId"))
		assert.Equal(t, typeAlbum, query.Get("IncludeItemTypes"))
		assert.Equal(t, "true", query.Get("Recursive"))
		assert.Equal(t, "DateCreated,SortName", query.Get("SortBy"))
		assert.Equal(t, "Descending,Ascending", query.Get("SortOrder"))
		assert.Equal(t, "Genres,DateCreated,SortName", query.Get("Fields"),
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

		body, err := json.Marshal(itemsResult{Items: page, TotalRecordCount: len(listing)})
		assert.NoError(t, err)
		_, _ = w.Write(body)
	})
}

// TestAlbums covers paging through the album listing, alone and filtered by album artist. It covers
// full pages, the short page that ends the listing, and a page past the end. The total always
// counts the whole listing, whatever page was asked for.
func TestAlbums(t *testing.T) {
	t.Parallel()

	client := newClient(t, albumLibrary(t, fakeAlbums()), jellyfintest.ServerToken)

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
		// limit is the most albums on the page.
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

			albums, total, err := client.Albums(t.Context(), jellyfintest.CatalogUserID, catalog.AlbumQuery{
				Artist: tt.artistID, Offset: tt.offset, Limit: tt.limit, Sort: catalog.SortAdded,
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, ids(albums))
			assert.Equal(t, tt.total, total)
		})
	}
}

// TestAlbumShelves covers browsing the albums by genre and decade. A genre's or a decade's albums
// query /Items for its genre or its ten years. /Genres lists the albums' genres and /Items/Filters
// the years they come from.
func TestAlbumShelves(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		assert.Equal(t, "MusicAlbum", query.Get("IncludeItemTypes"), r.URL.Path)

		switch r.URL.Path {
		case "/Items":
			if genre := query.Get("Genres"); genre != "" {
				assert.Equal(t, "Trip hop", genre)
			} else {
				assert.Equal(t, "1990,1991,1992,1993,1994,1995,1996,1997,1998,1999", query.Get("Years"))
			}

			_, _ = w.Write([]byte(`{"Items":[{"Id":"al1","Name":"Mezzanine"}],"TotalRecordCount":1}`))
		case "/Genres":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"g1","Name":"Ambient"},{"Id":"g2","Name":"Trip hop"}]}`))
		case "/Items/Filters":
			_, _ = w.Write([]byte(`{"Genres":["Ambient"],"Years":[1998,1991,2007]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := newClient(t, server, jellyfintest.ServerToken)

	for _, query := range []catalog.AlbumQuery{{Genre: "Trip hop", Limit: 5}, {Decade: 1990, Limit: 5}} {
		albums, total, err := client.Albums(t.Context(), "u1", query)
		require.NoError(t, err)
		assert.Equal(t, []string{"al1"}, ids(albums))
		assert.Equal(t, 1, total)
	}

	genres, err := client.AlbumGenres(t.Context(), "u1")
	require.NoError(t, err)
	assert.Equal(t, []string{"Ambient", "Trip hop"}, genres)

	years, err := client.AlbumYears(t.Context(), "u1")
	require.NoError(t, err)
	assert.Equal(t, []int{1998, 1991, 2007}, years)
}

// TestAlbumsDecode covers an album as Jellyfin sends it, with its album artists and their IDs, its
// child count, and the length of all its tracks.
func TestAlbumsDecode(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[{"Name":"Mezzanine","ServerId":"srv1","Id":"al3",
			"DateCreated":"2024-05-01T10:00:00.0000000Z","RunTimeTicks":38510000000,"ProductionYear":1998,
			"IsFolder":true,"Type":"MusicAlbum","Artists":["Massive Attack"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"}],"AlbumArtist":"Massive Attack",
			"AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],"LocationType":"FileSystem"}],
			"TotalRecordCount":1,"StartIndex":0}`)
	})

	albums, total, err := newClient(t, server, jellyfintest.ServerToken).Albums(t.Context(), jellyfintest.CatalogUserID, catalog.AlbumQuery{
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

// TestAlbumsSorts covers the SortBy and SortOrder each album order sends, for every album and for
// one album artist.
//
// SortName breaks every tie but the random order's, for an album artist's albums too. The paging
// and the other parameters stay as the default order sends them. A value that is not an order is
// refused before any request.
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

				server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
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

				albums, total, err := newClient(t, server, jellyfintest.ServerToken).Albums(t.Context(), jellyfintest.CatalogUserID,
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

		server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			writeJSON(w, `{"Items":[],"TotalRecordCount":0}`)
		})

		albums, total, err := newClient(t, server, jellyfintest.ServerToken).Albums(t.Context(), jellyfintest.CatalogUserID,
			catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 2, Sort: catalog.AlbumSort(99)})
		require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
		assert.Nil(t, albums)
		assert.Zero(t, total)
		assert.Zero(t, calls.Load())
	})
}

// TestAlbumTracks covers listing an album's tracks through every folder below it in disc and track
// order, each with its numbers and artists.
func TestAlbumTracks(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		assert.Equal(t, "/Items", r.URL.Path)
		assert.Equal(t, jellyfintest.CatalogUserID, query.Get("userId"))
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

	tracks, err := newClient(t, server, jellyfintest.ServerToken).AlbumTracks(t.Context(), jellyfintest.CatalogUserID, "al3")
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

// TestBrowseErrors covers the failures album and track listings report, each of which includes its
// listing and never the token:
//   - a refused token.
//   - a server error.
//   - an item ID the server rejects.
//   - a body that is not JSON.
//   - a context that has ended.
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
			want: errBadCredentials, answer: answerEmpty, name: "refused token", token: "wrong", canceled: false,
		},
		{
			want: errBadResponse, name: "server error", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		},
		{
			want: errBadResponse, name: "rejected ID", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { http.Error(w, "Invalid parent id", http.StatusBadRequest) },
		},
		{
			want: errBadResponse, name: "not JSON", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) },
		},
		{
			want: context.Canceled, answer: answerEmpty, name: "canceled", token: jellyfintest.ServerToken, canceled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) { tt.answer(w) })
			client := newClient(t, server, tt.token)

			ctx, cancel := context.WithCancel(t.Context())
			if tt.canceled {
				cancel()
			}

			defer cancel()

			_, _, err := client.Albums(ctx, jellyfintest.CatalogUserID, catalog.AlbumQuery{Artist: "ar1", Offset: 0, Limit: 100, Sort: catalog.SortAdded})
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "albums: ")
			assert.NotContains(t, err.Error(), jellyfintest.ServerToken)

			_, err = client.AlbumTracks(ctx, jellyfintest.CatalogUserID, "al3")
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "album tracks: ")
			assert.NotContains(t, err.Error(), jellyfintest.ServerToken)
		})
	}
}

// TestAlbumTracksEmptyID covers an empty album ID failing before any request, because the server
// would read a missing parent as the whole library and list every track in it.
func TestAlbumTracksEmptyID(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		answerEmpty(w)
	})

	tracks, err := newClient(t, server, jellyfintest.ServerToken).AlbumTracks(t.Context(), jellyfintest.CatalogUserID, "")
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

// pagedCall is one of the paged listings, called through its method expression so that one test
// covers both.
type pagedCall struct {
	// call lists one page.
	call func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error)
	// name names the listing, and is how its errors start.
	name string
	// library is what the fake server holds for the listing, in listing order.
	library []Item
}

// listings returns the paged listings, each with a library of five items.
//
// Returns:
//   - []pagedCall: the album artist and track listings.
func listings() []pagedCall {
	return []pagedCall{
		{
			call: func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
				return c.AlbumArtists(ctx, userID, &catalog.ArtistQuery{
					Offset: offset, Limit: limit, Sort: catalog.ArtistName, Reversed: false,
				})
			},
			name:    "album artists",
			library: []Item{{ID: "ar1"}, {ID: "ar2"}, {ID: "ar3"}, {ID: "ar4"}, {ID: "ar5"}},
		},
		{
			call: func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
				return c.Tracks(ctx, userID, &catalog.TrackQuery{
					Offset: offset, Limit: limit, Sort: catalog.TrackArtist, Reversed: false,
				})
			},
			name:    "tracks",
			library: []Item{{ID: "s1"}, {ID: "s2"}, {ID: "s3"}, {ID: "s4"}, {ID: "s5"}},
		},
	}
}

// pagedLibrary serves items the way Jellyfin pages a listing. It counts them in TotalRecordCount
// and then cuts them by StartIndex and Limit.
//
// Parameters:
//   - t: the test.
//   - items: the listing, in order.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func pagedLibrary(t *testing.T, items []Item) *httptest.Server {
	t.Helper()

	return jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		start, err := strconv.Atoi(query.Get("StartIndex"))
		assert.NoError(t, err)

		limit, err := strconv.Atoi(query.Get("Limit"))
		assert.NoError(t, err)

		page := items[min(start, len(items)):min(start+limit, len(items))]

		body, err := json.Marshal(itemsResult{Items: page, TotalRecordCount: len(items)})
		assert.NoError(t, err)
		_, _ = w.Write(body)
	})
}

// TestListingQuery covers the exact request each listing sends.
//
// The artist listing sends no Recursive, IncludeItemTypes, or Fields, since an item type would make
// the server count every artist's items. The track listing requests the tracks' genres and leaves
// out their streams. The server would look them up for every track on the page.
func TestListingQuery(t *testing.T) {
	t.Parallel()

	// shared are the parameters both listings send.
	shared := url.Values{
		"userId":                 {jellyfintest.CatalogUserID},
		"EnableImages":           {"false"},
		"EnableUserData":         {"false"},
		"StartIndex":             {"40"},
		"Limit":                  {"20"},
		"EnableTotalRecordCount": {"true"},
	}

	// tests lists each listing with the request it should send for offset 40 and limit 20.
	tests := []struct {
		// want are the request's parameters beyond shared.
		want url.Values
		// call lists one page.
		call func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error)
		// name names the case.
		name string
		// path is the API path.
		path string
	}{
		{
			want: url.Values{"SortBy": {"SortName"}, "SortOrder": {"Ascending"}},
			call: func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
				return c.AlbumArtists(ctx, userID, &catalog.ArtistQuery{
					Offset: offset, Limit: limit, Sort: catalog.ArtistName, Reversed: false,
				})
			},
			name: "album artists", path: "/Artists/AlbumArtists",
		},
		{
			want: url.Values{
				"IncludeItemTypes": {typeAudio},
				"Recursive":        {"true"},
				"SortBy":           {"AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName"},
				"SortOrder":        {"Ascending,Ascending,Ascending,Ascending,Ascending"},
				"Fields":           {"Genres,DateCreated,SortName"},
			},
			call: func(c *Client, ctx context.Context, userID string, offset, limit int) ([]Item, int, error) {
				return c.Tracks(ctx, userID, &catalog.TrackQuery{
					Offset: offset, Limit: limit, Sort: catalog.TrackArtist, Reversed: false,
				})
			},
			name: "tracks", path: "/Items",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// One slot takes the only request, which the handler sends without waiting on the test.
			requests := make(chan *url.URL, 1)

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				requests <- r.URL

				answerEmpty(w)
			})

			_, _, err := tt.call(newClient(t, server, jellyfintest.ServerToken), t.Context(), jellyfintest.CatalogUserID, 40, 20)
			require.NoError(t, err)

			want := maps.Clone(shared)
			maps.Copy(want, tt.want)

			got := next(t, requests)
			assert.Equal(t, tt.path, got.Path)
			assert.Equal(t, want, got.Query())
		})
	}
}

// TestListingPages covers paging through each listing. The pages are full ones, the short one that
// ends the listing, one past the end, and the whole listing in one. The total always counts the
// whole listing, whatever page was asked for.
func TestListingPages(t *testing.T) {
	t.Parallel()

	// tests lists each page, by the positions in the library of its items.
	tests := []struct {
		// name names the case.
		name string
		// want are the positions of the items on the page.
		want []int
		// offset is how many items come before the page.
		offset int
		// limit is the most items on the page.
		limit int
	}{
		{name: "first page", want: []int{0, 1}, offset: 0, limit: 2},
		{name: "next page", want: []int{2, 3}, offset: 2, limit: 2},
		{name: "short last page", want: []int{4}, offset: 4, limit: 2},
		{name: "past the end", want: []int{}, offset: 9, limit: 2},
		{name: "whole listing", want: []int{0, 1, 2, 3, 4}, offset: 0, limit: 100},
	}

	for _, list := range listings() {
		client := newClient(t, pagedLibrary(t, list.library), jellyfintest.ServerToken)

		for _, tt := range tests {
			t.Run(list.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				want := make([]string, 0, len(tt.want))
				for _, position := range tt.want {
					want = append(want, list.library[position].ID)
				}

				items, total, err := list.call(client, t.Context(), jellyfintest.CatalogUserID, tt.offset, tt.limit)
				require.NoError(t, err)
				assert.Equal(t, want, ids(items))
				assert.Equal(t, len(list.library), total)
			})
		}
	}
}

// TestListingEmpty covers an empty library, both as Jellyfin sends it and as a bare object without
// items or a total.
func TestListingEmpty(t *testing.T) {
	t.Parallel()

	// tests lists each way the server says the library is empty.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's response.
		body string
	}{
		{name: "empty listing", body: `{"Items":[],"TotalRecordCount":0,"StartIndex":0}`},
		{name: "bare object", body: `{}`},
	}

	for _, list := range listings() {
		for _, tt := range tests {
			t.Run(list.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, tt.body) })

				items, total, err := list.call(newClient(t, server, jellyfintest.ServerToken), t.Context(), jellyfintest.CatalogUserID, 0, 50)
				require.NoError(t, err)
				assert.Empty(t, items)
				assert.Zero(t, total)
			})
		}
	}
}

// TestAlbumArtistsDecode covers album artists as Jellyfin sends them. An album count the server
// sends is kept, and one it leaves out or sends as null is 0.
func TestAlbumArtistsDecode(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[
			{"Name":"Massive Attack","ServerId":"srv1","Id":"ar1","ChannelId":null,"RunTimeTicks":0,
			"IsFolder":true,"Type":"MusicArtist","AlbumCount":3,"SongCount":34,"LocationType":"FileSystem",
			"MediaType":"Unknown"},
			{"Name":"Portishead","ServerId":"srv1","Id":"ar2","IsFolder":true,"Type":"MusicArtist",
			"LocationType":"FileSystem","MediaType":"Unknown"},
			{"Name":"Tricky","ServerId":"srv1","Id":"ar3","IsFolder":true,"Type":"MusicArtist",
			"AlbumCount":null}
			],"TotalRecordCount":41,"StartIndex":0}`)
	})

	artists, total, err := newClient(t, server, jellyfintest.ServerToken).AlbumArtists(t.Context(), jellyfintest.CatalogUserID, &catalog.ArtistQuery{Offset: 0, Limit: 3})
	require.NoError(t, err)
	require.Len(t, artists, 3)
	assert.Equal(t, 41, total)

	assert.Equal(t, "ar1", artists[0].ID)
	assert.Equal(t, "Massive Attack", artists[0].Name)
	assert.Equal(t, 3, artists[0].AlbumCount)
	assert.Equal(t, "Portishead", artists[1].Name)
	assert.Zero(t, artists[1].AlbumCount)
	assert.Zero(t, artists[2].AlbumCount)
}

// TestTracksDecode covers a track as Jellyfin sends it in the track listing, with every field the
// track mapping reads.
func TestTracksDecode(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[
			{"Name":"Teardrop","ServerId":"srv1","Id":"s3","Container":"flac","RunTimeTicks":3290000000,
			"ProductionYear":1998,"IndexNumber":3,"ParentIndexNumber":1,"IsFolder":false,"Type":"Audio",
			"Artists":["Massive Attack","Elizabeth Fraser"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"},{"Name":"Elizabeth Fraser","Id":"ar7"}],
			"Album":"Mezzanine","AlbumId":"al3","AlbumArtist":"Massive Attack",
			"AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],"MediaType":"Audio"}
			],"TotalRecordCount":1207,"StartIndex":200}`)
	})

	tracks, total, err := newClient(t, server, jellyfintest.ServerToken).Tracks(t.Context(), jellyfintest.CatalogUserID, &catalog.TrackQuery{Offset: 200, Limit: 1})
	require.NoError(t, err)
	require.Len(t, tracks, 1)
	assert.Equal(t, 1207, total)

	track := tracks[0]
	assert.Equal(t, "s3", track.ID)
	assert.Equal(t, "Teardrop", track.Name)
	assert.Equal(t, "Mezzanine", track.Album)
	assert.Equal(t, "Massive Attack", track.AlbumArtist)
	assert.Equal(t, []string{"Massive Attack", "Elizabeth Fraser"}, track.Artists)
	assert.Equal(t, []NameID{{ID: "ar1", Name: "Massive Attack"}, {ID: "ar7", Name: "Elizabeth Fraser"}},
		track.ArtistItems)
	assert.Equal(t, "flac", track.Container)
	assert.Equal(t, 1998, track.ProductionYear)
	assert.Equal(t, 3, track.IndexNumber)
	assert.Equal(t, 1, track.ParentIndexNumber)
	assert.Equal(t, 329*time.Second, track.Length())
}

// TestListingErrors covers the failures each listing reports.
//
// Each includes its listing. They are a token the server refuses, a user the server rejects with a
// 403, a missing endpoint, a server error, a body that is not JSON, and a context that has ended. A
// failed listing's items are empty and its total is 0, and its error does not contain the token.
func TestListingErrors(t *testing.T) {
	t.Parallel()

	// tests lists each way the server, or the caller's context, fails a listing.
	tests := []struct {
		// want is the error the listing should wrap.
		want error
		// answer writes the server's response.
		answer func(w http.ResponseWriter)
		// name names the case.
		name string
		// token is the access token the client sends.
		token string
		// canceled is whether the context ends before the listing starts.
		canceled bool
	}{
		{
			want: errBadCredentials, answer: answerEmpty, name: "refused token", token: "wrong", canceled: false,
		},
		{
			want: errBadCredentials, name: "forbidden", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusForbidden) },
		},
		{
			want: ErrNotFound, name: "not found", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		},
		{
			want: errBadResponse, name: "server error", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		},
		{
			want: errBadResponse, name: "not JSON", token: jellyfintest.ServerToken, canceled: false,
			answer: func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) },
		},
		{
			want: context.Canceled, answer: answerEmpty, name: "canceled", token: jellyfintest.ServerToken, canceled: true,
		},
	}

	for _, list := range listings() {
		for _, tt := range tests {
			t.Run(list.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) { tt.answer(w) })

				ctx, cancel := context.WithCancel(t.Context())
				if tt.canceled {
					cancel()
				}

				defer cancel()

				items, total, err := list.call(newClient(t, server, tt.token), ctx, jellyfintest.CatalogUserID, 0, 50)
				require.ErrorIs(t, err, tt.want)
				require.ErrorContains(t, err, list.name+": ")
				assert.NotContains(t, err.Error(), jellyfintest.ServerToken)
				assert.Nil(t, items)
				assert.Zero(t, total)
			})
		}
	}
}
