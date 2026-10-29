// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fiveSongs is the library the paging tests list, in the server's natural order.
var fiveSongs = []Song{
	{ID: "s1", Title: "Teardrop", Album: "Mezzanine", Artist: "Massive Attack", Track: 3, DiscNumber: 1},
	{ID: "s2", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack", Track: 1, DiscNumber: 1},
	{ID: "s3", Title: "Roads", Album: "Dummy", Artist: "Portishead", Track: 10, DiscNumber: 1},
	{ID: "s4", Title: "Glory Box", Album: "Dummy", Artist: "Portishead", Track: 11, DiscNumber: 1},
	{ID: "s5", Title: "Unfinished Sympathy", Album: "Blue Lines", Artist: "Massive Attack", Track: 5},
}

// libraryServer answers search3 with the page of the five test songs that songOffset and
// songCount select, as a server that honors paging does. It first checks the parameters every
// Songs call sends.
//
// Parameters:
//   - t: the test.
//   - check: inspects the query of each request before the server answers it.
//
// Returns:
//   - *Client: a client of the server.
func libraryServer(t *testing.T, check func(query url.Values)) *Client {
	t.Helper()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertListsSongs(t, r)

		query := r.URL.Query()
		check(query)

		offset, err := strconv.Atoi(query.Get("songOffset"))
		assert.NoError(t, err)

		count, err := strconv.Atoi(query.Get("songCount"))
		assert.NoError(t, err)

		start := min(max(offset, 0), len(fiveSongs))
		page := fiveSongs[start:min(start+max(count, 0), len(fiveSongs))]
		songs, _ := json.Marshal(page)

		writeJSON(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":`+string(songs)+`}}}`)
	})

	return newClient(t, server, testPassword)
}

// assertListsSongs checks that a request is the search3 call Songs makes: the empty query, sent
// as two double quotes, and artist and album counts of 0.
//
// Parameters:
//   - t: the test.
//   - r: the request.
func assertListsSongs(t *testing.T, r *http.Request) {
	t.Helper()

	query := r.URL.Query()
	assert.Equal(t, "/rest/search3", r.URL.Path)
	assert.Equal(t, []string{`""`}, query["query"])
	assert.Equal(t, []string{"0"}, query["artistCount"])
	assert.Equal(t, []string{"0"}, query["albumCount"])
}

// TestSongsPaging covers the songOffset and songCount sent for each page and their clamping. It
// also covers full pages, a short final page and a page past the end of the library.
func TestSongsPaging(t *testing.T) {
	t.Parallel()

	// tests lists the page the caller asks for and what the server sees. It also lists the songs
	// the caller gets.
	tests := []struct {
		// name names the case.
		name string
		// wantOffset and wantCount are the songOffset and songCount the server sees.
		wantOffset, wantCount string
		// want is the page Songs returns.
		want []Song
		// offset and count are what the caller asks for.
		offset, count int
	}{
		{
			name: "first page", offset: 0, count: 2,
			wantOffset: "0", wantCount: "2", want: fiveSongs[0:2],
		},
		{
			name: "middle page", offset: 2, count: 2,
			wantOffset: "2", wantCount: "2", want: fiveSongs[2:4],
		},
		{
			name: "short final page", offset: 4, count: 2,
			wantOffset: "4", wantCount: "2", want: fiveSongs[4:5],
		},
		{
			name: "page past the end", offset: 5, count: 2,
			wantOffset: "5", wantCount: "2", want: nil,
		},
		{
			name: "negative offset starts at the top", offset: -3, count: 2,
			wantOffset: "0", wantCount: "2", want: fiveSongs[0:2],
		},
		{
			name: "count below one asks for one", offset: 1, count: 0,
			wantOffset: "1", wantCount: "1", want: fiveSongs[1:2],
		},
		{
			name: "count above the limit asks for 500", offset: 0, count: 5000,
			wantOffset: "0", wantCount: "500", want: fiveSongs,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := libraryServer(t, func(query url.Values) {
				assert.Equal(t, tt.wantOffset, query.Get("songOffset"))
				assert.Equal(t, tt.wantCount, query.Get("songCount"))
			})

			got, err := client.Songs(t.Context(), tt.offset, tt.count)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSongsWalk covers paging through the whole library with songOffset until a short page ends
// it, every song arriving once and in the server's order.
func TestSongsWalk(t *testing.T) {
	t.Parallel()

	const size = 2

	var requests atomic.Int32

	client := libraryServer(t, func(url.Values) { requests.Add(1) })

	var got []Song

	for offset := 0; ; {
		page, err := client.Songs(t.Context(), offset, size)
		require.NoError(t, err)

		got = append(got, page...)
		offset += len(page)

		if len(page) < size {
			break
		}
	}

	assert.Equal(t, fiveSongs, got)
	assert.Equal(t, int32(3), requests.Load(), "pages of 2, 2 and 1")
}

// TestSongs covers decoding a song's fields, its bitrate among them. Songs ignores artists and
// albums a server sends despite counts of 0 and cuts a page the server overfills. It also
// covers answers that hold no songs.
func TestSongs(t *testing.T) {
	t.Parallel()

	teardrop := Song{
		ID: "s1", Title: "Teardrop", Album: "Mezzanine", Artist: "Massive Attack",
		DisplayAlbumArtist: "Massive Attack", Genre: "Trip-Hop", Suffix: "flac", ContentType: "audio/flac",
		Size: 41_234_567, Duration: 330, Track: 3, DiscNumber: 1, Year: 1998, BitRate: 1000,
	}
	angel := Song{
		ID: "s2", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack",
		Suffix: "mp3", ContentType: "audio/mpeg", Duration: 379, Track: 1, DiscNumber: 1, Year: 1998,
	}

	// twoSongs is a search3 answer of two songs, with an artist and an album the server should
	// not have sent and song fields gofi does not read.
	const twoSongs = `{"subsonic-response":{"status":"ok","searchResult3":{
		"artist":[{"id":"ar1","name":"Massive Attack"}],
		"album":[{"id":"al1","name":"Mezzanine"}],
		"song":[
			{"id":"s1","parent":"al1","isDir":false,"title":"Teardrop","album":"Mezzanine",
			 "artist":"Massive Attack","displayAlbumArtist":"Massive Attack","genre":"Trip-Hop",
			 "track":3,"discNumber":1,"year":1998,"size":41234567,"duration":330,"suffix":"flac",
			 "contentType":"audio/flac","bitRate":1000,"path":"Massive Attack/Mezzanine/03.flac",
			 "created":"2024-05-01T10:00:00Z","type":"music"},
			{"id":"s2","title":"Angel","album":"Mezzanine","artist":"Massive Attack","track":1,
			 "discNumber":1,"year":1998,"duration":379,"suffix":"mp3","contentType":"audio/mpeg"}
		]}}}`

	// tests lists what the caller asks for and what the server answers. It also lists what Songs
	// makes of it.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the page Songs returns.
		want []Song
		// count is the page size the caller asks for.
		count int
	}{
		{name: "fields decoded", body: twoSongs, count: 10, want: []Song{teardrop, angel}},
		{name: "overfilled page is cut", body: twoSongs, count: 1, want: []Song{teardrop}},
		{
			name: "empty song list", count: 10, want: nil,
			body: `{"subsonic-response":{"status":"ok","searchResult3":{"song":[]}}}`,
		},
		{
			name: "empty result", count: 10, want: nil,
			body: `{"subsonic-response":{"status":"ok","searchResult3":{}}}`,
		},
		{
			name: "no result at all", count: 10, want: nil,
			body: `{"subsonic-response":{"status":"ok"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
				assertListsSongs(t, r)
				assert.Equal(t, strconv.Itoa(tt.count), r.URL.Query().Get("songCount"))
				writeJSON(w, tt.body)
			})

			got, err := newClient(t, server, testPassword).Songs(t.Context(), 0, tt.count)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSongsErrors covers Songs passing on the Subsonic error envelope, a refused login, an HTTP
// failure and a body that is not Subsonic JSON. Songs returns no songs beside the error.
func TestSongsErrors(t *testing.T) {
	t.Parallel()

	// tests lists the failures a server can answer with and the error Songs returns.
	tests := []struct {
		// wantErr is the error Songs returns.
		wantErr error
		// name names the case.
		name string
		// password is the password the client logs in with.
		password string
		// body is the server's answer.
		body string
		// status is the HTTP status the server answers with.
		status int
	}{
		{
			name: "server error", password: testPassword, status: http.StatusOK,
			body:    `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`,
			wantErr: ErrNotFound,
		},
		{
			name: "refused login", password: "wrong", status: http.StatusOK, body: "", wantErr: ErrBadCredentials,
		},
		{
			name: "HTTP failure", password: testPassword, status: http.StatusBadGateway, body: "down",
			wantErr: ErrBadResponse,
		},
		{
			name: "not Subsonic JSON", password: testPassword, status: http.StatusOK, body: "<html>",
			wantErr: ErrBadResponse,
		},
		{
			name: "failed without an error", password: testPassword, status: http.StatusOK,
			body: `{"subsonic-response":{"status":"failed"}}`, wantErr: ErrBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			got, err := newClient(t, server, tt.password).Songs(t.Context(), 0, 10)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
		})
	}
}
