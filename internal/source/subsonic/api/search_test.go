// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
)

// everyKind is a search3 answer with two artists, two albums, and two songs. It holds fields gofi
// does not read, and one artist without an album count.
const everyKind = `{"subsonic-response":{"status":"ok","searchResult3":{
	"artist":[
		{"id":"ar1","name":"Massive Attack","albumCount":6,"coverArt":"ar-ar1"},
		{"id":"ar2","name":"Massive Attack vs Mad Professor"}
	],
	"album":[
		{"id":"al1","name":"Mezzanine","artist":"Massive Attack","artistId":"ar1","year":1998,
		 "songCount":11,"duration":3800},
		{"id":"al4","name":"No Protection","artist":"Massive Attack vs Mad Professor","artistId":"ar2",
		 "year":1995,"songCount":8,"duration":2950}
	],
	"song":[
		{"id":"s9","title":"Angel","album":"Mezzanine","artist":"Massive Attack","duration":379,
		 "track":1,"discNumber":1,"year":1998,"suffix":"flac","contentType":"audio/flac","bitRate":1011},
		{"id":"s2","title":"Risingson","album":"Mezzanine","artist":"Massive Attack","duration":298,
		 "track":2,"discNumber":1,"year":1998,"suffix":"mp3","contentType":"audio/mpeg","bitRate":320}
	]
}}}`

// TestSearch covers the query and counts sent for each kind.
//
// A count of 0 skips its kind even when the server sends results of that kind. Counts are capped at
// the page limit, and an overfilled answer is cut to them. It also covers answers that found
// nothing.
func TestSearch(t *testing.T) {
	t.Parallel()

	massive := Artist{ID: "ar1", Name: "Massive Attack", AlbumCount: 6}
	madProfessor := Artist{ID: "ar2", Name: "Massive Attack vs Mad Professor", AlbumCount: 0}
	mezzanine := Album{
		ID: "al1", Name: "Mezzanine", Artist: "Massive Attack", ArtistID: "ar1",
		Year: 1998, SongCount: 11, Duration: 3800,
	}
	noProtection := Album{
		ID: "al4", Name: "No Protection", Artist: "Massive Attack vs Mad Professor", ArtistID: "ar2",
		Year: 1995, SongCount: 8, Duration: 2950,
	}
	angel := Song{
		ID: "s9", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack", Duration: 379,
		Track: 1, DiscNumber: 1, Year: 1998, Suffix: "flac", ContentType: "audio/flac", BitRate: 1011,
	}
	risingson := Song{
		ID: "s2", Title: "Risingson", Album: "Mezzanine", Artist: "Massive Attack", Duration: 298,
		Track: 2, DiscNumber: 1, Year: 1998, Suffix: "mp3", ContentType: "audio/mpeg", BitRate: 320,
	}

	// tests lists what the caller asks for, what the server answers, and what Search makes of it.
	tests := []struct {
		// name names the case.
		name string
		// query is what the caller searches for.
		query string
		// body is the server's answer.
		body string
		// wantQuery is the query the server sees.
		wantQuery string
		// wantCounts holds the artistCount, albumCount, and songCount the server sees.
		wantCounts [3]string
		// want is the result Search returns.
		want Result
		// artists, albums, and songs are the counts the caller asks for.
		artists, albums, songs int
	}{
		{
			name: "every kind", query: "massive", body: everyKind, artists: 3, albums: 5, songs: 10,
			wantQuery: "massive", wantCounts: [3]string{"3", "5", "10"},
			want: Result{
				Artists: []Artist{massive, madProfessor},
				Albums:  []Album{mezzanine, noProtection},
				Songs:   []Song{angel, risingson},
			},
		},
		{
			name: "query trimmed", query: "  massive \t", body: everyKind, artists: 3, albums: 5, songs: 10,
			wantQuery: "massive", wantCounts: [3]string{"3", "5", "10"},
			want: Result{
				Artists: []Artist{massive, madProfessor},
				Albums:  []Album{mezzanine, noProtection},
				Songs:   []Song{angel, risingson},
			},
		},
		{
			name: "count of 0 skips artists", query: "massive", body: everyKind, artists: 0, albums: 5, songs: 10,
			wantQuery: "massive", wantCounts: [3]string{"0", "5", "10"},
			want: Result{
				Artists: nil,
				Albums:  []Album{mezzanine, noProtection},
				Songs:   []Song{angel, risingson},
			},
		},
		{
			name: "songs only", query: "massive", body: everyKind, artists: 0, albums: 0, songs: 50,
			wantQuery: "massive", wantCounts: [3]string{"0", "0", "50"},
			want: Result{Artists: nil, Albums: nil, Songs: []Song{angel, risingson}},
		},
		{
			name: "negative count skips its kind", query: "massive", body: everyKind, artists: -1, albums: 1, songs: 1,
			wantQuery: "massive", wantCounts: [3]string{"0", "1", "1"},
			want: Result{Artists: nil, Albums: []Album{mezzanine}, Songs: []Song{angel}},
		},
		{
			name: "overfilled answer is cut", query: "massive", body: everyKind, artists: 1, albums: 1, songs: 1,
			wantQuery: "massive", wantCounts: [3]string{"1", "1", "1"},
			want: Result{Artists: []Artist{massive}, Albums: []Album{mezzanine}, Songs: []Song{angel}},
		},
		{
			name: "counts held to the limit", query: "massive", body: everyKind, artists: 900, albums: 501, songs: 5000,
			wantQuery: "massive", wantCounts: [3]string{"500", "500", "500"},
			want: Result{
				Artists: []Artist{massive, madProfessor},
				Albums:  []Album{mezzanine, noProtection},
				Songs:   []Song{angel, risingson},
			},
		},
		{
			name: "nothing found", query: "zzz", body: `{"subsonic-response":{"status":"ok","searchResult3":{}}}`,
			artists: 3, albums: 5, songs: 10, wantQuery: "zzz", wantCounts: [3]string{"3", "5", "10"},
			want: Result{},
		},
		{
			name: "empty lists", query: "zzz",
			body:    `{"subsonic-response":{"status":"ok","searchResult3":{"artist":[],"album":[],"song":[]}}}`,
			artists: 3, albums: 5, songs: 10, wantQuery: "zzz", wantCounts: [3]string{"3", "5", "10"},
			want: Result{},
		},
		{
			name: "no result at all", query: "zzz", body: `{"subsonic-response":{"status":"ok"}}`,
			artists: 3, albums: 5, songs: 10, wantQuery: "zzz", wantCounts: [3]string{"3", "5", "10"},
			want: Result{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				assert.Equal(t, "/rest/search3", r.URL.Path)
				assert.Equal(t, tt.wantQuery, query.Get("query"))
				assert.Equal(t, tt.wantCounts, [3]string{
					query.Get("artistCount"), query.Get("albumCount"), query.Get("songCount"),
				})
				subsonictest.WriteJSON(w, tt.body)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).Search(t.Context(), tt.query, tt.artists, tt.albums, tt.songs)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSearchSendsNothing covers searches that cannot match anything returning an empty result
// without a request. One has a blank query, and the others have counts that skip every kind.
func TestSearchSendsNothing(t *testing.T) {
	t.Parallel()

	// tests lists searches that need no request.
	tests := []struct {
		// name names the case.
		name string
		// query is what the caller searches for.
		query string
		// artists, albums, and songs are the counts the caller asks for.
		artists, albums, songs int
	}{
		{name: "empty query", query: "", artists: 3, albums: 5, songs: 10},
		{name: "blank query", query: " \t\n", artists: 3, albums: 5, songs: 10},
		{name: "every count 0", query: "massive", artists: 0, albums: 0, songs: 0},
		{name: "every count negative", query: "massive", artists: -3, albums: -5, songs: -10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				subsonictest.WriteJSON(w, everyKind)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).Search(t.Context(), tt.query, tt.artists, tt.albums, tt.songs)
			require.NoError(t, err)
			assert.Equal(t, Result{}, got)
			assert.Zero(t, requests.Load(), "no request reaches the server")
		})
	}
}

// TestSearchErrors covers a search passing on the Subsonic error envelope, a refused login, an HTTP
// failure, and a body that is not Subsonic JSON. The search returns an empty result beside the
// error.
func TestSearchErrors(t *testing.T) {
	t.Parallel()

	// tests lists the failures a server can answer with and the error Search returns.
	tests := []struct {
		// wantErr is the error Search returns.
		wantErr error
		// name names the case.
		name string
		// password is the password the client logs in with.
		password string
		// body is the server's answer.
		body string
		// status is the HTTP status of the server's answer.
		status int
	}{
		{
			name: "server error", password: subsonictest.ServerPassword, status: http.StatusOK,
			body:    `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`,
			wantErr: ErrNotFound,
		},
		{
			name: "refused login", password: "wrong", status: http.StatusOK, body: "", wantErr: errBadCredentials,
		},
		{
			name: "HTTP failure", password: subsonictest.ServerPassword, status: http.StatusBadGateway, body: "down",
			wantErr: errBadResponse,
		},
		{
			name: "not Subsonic JSON", password: subsonictest.ServerPassword, status: http.StatusOK, body: "<html>",
			wantErr: errBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			got, err := newClient(t, server, tt.password).Search(t.Context(), "massive", 3, 5, 10)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, Result{}, got)
		})
	}
}

// TestSearchServerMessage covers a generic server error reaching the caller with the server's
// code and message.
func TestSearchServerMessage(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":10,"message":"missing query"}}}`)
	})

	_, err := newClient(t, server, subsonictest.ServerPassword).Search(t.Context(), "massive", 1, 1, 1)

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 10, apiErr.Code)
	assert.Equal(t, "search3: server error 10: missing query", err.Error())
}
