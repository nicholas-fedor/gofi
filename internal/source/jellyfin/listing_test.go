// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
			call: (*Client).AlbumArtists, name: "album artists",
			library: []Item{{ID: "ar1"}, {ID: "ar2"}, {ID: "ar3"}, {ID: "ar4"}, {ID: "ar5"}},
		},
		{
			call: (*Client).Tracks, name: "tracks",
			library: []Item{{ID: "s1"}, {ID: "s2"}, {ID: "s3"}, {ID: "s4"}, {ID: "s5"}},
		},
	}
}

// pagedLibrary serves items the way Jellyfin pages a listing: cut by StartIndex and Limit, and
// counted in TotalRecordCount before the cut.
//
// Parameters:
//   - t: the test.
//   - items: the listing, in order.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func pagedLibrary(t *testing.T, items []Item) *httptest.Server {
	t.Helper()

	return fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		start, err := strconv.Atoi(query.Get("StartIndex"))
		assert.NoError(t, err)

		limit, err := strconv.Atoi(query.Get("Limit"))
		assert.NoError(t, err)

		page := items[min(start, len(items)):min(start+limit, len(items))]

		body, _ := json.Marshal(itemsResult{Items: page, TotalRecordCount: len(items)})
		_, _ = w.Write(body)
	})
}

// TestListingQuery covers the exact request each listing sends. The artist listing sends no
// Recursive, IncludeItemTypes or Fields, since an item type would make the server count every
// artist's items. The track listing asks for the tracks' genres and not their streams, which
// the server would look up for every track on the page.
func TestListingQuery(t *testing.T) {
	t.Parallel()

	// shared are the parameters both listings send.
	shared := url.Values{
		"userId":                 {testUserID},
		"EnableImages":           {"false"},
		"EnableUserData":         {"false"},
		"StartIndex":             {"40"},
		"Limit":                  {"20"},
		"EnableTotalRecordCount": {"true"},
		"SortOrder":              {"Ascending"},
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
			want: url.Values{"SortBy": {"SortName"}}, call: (*Client).AlbumArtists,
			name: "album artists", path: "/Artists/AlbumArtists",
		},
		{
			want: url.Values{
				"IncludeItemTypes": {typeAudio},
				"Recursive":        {"true"},
				"SortBy":           {"AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName"},
				"Fields":           {"Genres"},
			},
			call: (*Client).Tracks, name: "tracks", path: "/Items",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// One slot for the only request, so the handler never waits on the test.
			requests := make(chan *url.URL, 1)

			server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
				requests <- r.URL

				answerEmpty(w)
			})

			_, _, err := tt.call(newClient(t, server, testToken), t.Context(), testUserID, 40, 20)
			require.NoError(t, err)

			want := maps.Clone(shared)
			maps.Copy(want, tt.want)

			got := next(t, requests)
			assert.Equal(t, tt.path, got.Path)
			assert.Equal(t, want, got.Query())
		})
	}
}

// TestListingPages covers paging through each listing: full pages, the short page that ends the
// listing, a page past the end and the whole listing in one page. The total always counts the
// whole listing, whatever page was asked for.
func TestListingPages(t *testing.T) {
	t.Parallel()

	// tests lists each page, by the positions in the library of the items it holds.
	tests := []struct {
		// name names the case.
		name string
		// want are the positions of the items on the page.
		want []int
		// offset is how many items come before the page.
		offset int
		// limit is the most items the page holds.
		limit int
	}{
		{name: "first page", want: []int{0, 1}, offset: 0, limit: 2},
		{name: "next page", want: []int{2, 3}, offset: 2, limit: 2},
		{name: "short last page", want: []int{4}, offset: 4, limit: 2},
		{name: "past the end", want: []int{}, offset: 9, limit: 2},
		{name: "whole listing", want: []int{0, 1, 2, 3, 4}, offset: 0, limit: 100},
	}

	for _, list := range listings() {
		client := newClient(t, pagedLibrary(t, list.library), testToken)

		for _, tt := range tests {
			t.Run(list.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				want := make([]string, 0, len(tt.want))
				for _, position := range tt.want {
					want = append(want, list.library[position].ID)
				}

				items, total, err := list.call(client, t.Context(), testUserID, tt.offset, tt.limit)
				require.NoError(t, err)
				assert.Equal(t, want, ids(items))
				assert.Equal(t, len(list.library), total)
			})
		}
	}
}

// TestListingEmpty covers an empty library, both as Jellyfin sends it and as a bare object with
// no items and no total.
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

				server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, tt.body) })

				items, total, err := list.call(newClient(t, server, testToken), t.Context(), testUserID, 0, 50)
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

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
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

	artists, total, err := newClient(t, server, testToken).AlbumArtists(t.Context(), testUserID, 0, 3)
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

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"Items":[
			{"Name":"Teardrop","ServerId":"srv1","Id":"s3","Container":"flac","RunTimeTicks":3290000000,
			"ProductionYear":1998,"IndexNumber":3,"ParentIndexNumber":1,"IsFolder":false,"Type":"Audio",
			"Artists":["Massive Attack","Elizabeth Fraser"],
			"ArtistItems":[{"Name":"Massive Attack","Id":"ar1"},{"Name":"Elizabeth Fraser","Id":"ar7"}],
			"Album":"Mezzanine","AlbumId":"al3","AlbumArtist":"Massive Attack",
			"AlbumArtists":[{"Name":"Massive Attack","Id":"ar1"}],"MediaType":"Audio"}
			],"TotalRecordCount":1207,"StartIndex":200}`)
	})

	tracks, total, err := newClient(t, server, testToken).Tracks(t.Context(), testUserID, 200, 1)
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

// TestListingErrors covers the failures each listing reports, each naming its listing. They are
// a token the server refuses, a user the server forbids, a missing endpoint, a server error, a
// body that is not JSON and a context that has ended. A failed listing returns no items and no
// total, and its error never carries the token.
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
			want: ErrBadCredentials, answer: answerEmpty, name: "refused token", token: "wrong", canceled: false,
		},
		{
			want: ErrBadCredentials, name: "forbidden", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusForbidden) },
		},
		{
			want: ErrNotFound, name: "not found", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		},
		{
			want: ErrBadResponse, name: "server error", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		},
		{
			want: ErrBadResponse, name: "not JSON", token: testToken, canceled: false,
			answer: func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) },
		},
		{
			want: context.Canceled, answer: answerEmpty, name: "canceled", token: testToken, canceled: true,
		},
	}

	for _, list := range listings() {
		for _, tt := range tests {
			t.Run(list.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) { tt.answer(w) })

				ctx, cancel := context.WithCancel(t.Context())
				if tt.canceled {
					cancel()
				}

				defer cancel()

				items, total, err := list.call(newClient(t, server, tt.token), ctx, testUserID, 0, 50)
				require.ErrorIs(t, err, tt.want)
				require.ErrorContains(t, err, list.name+": ")
				assert.NotContains(t, err.Error(), testToken)
				assert.Nil(t, items)
				assert.Zero(t, total)
			})
		}
	}
}
