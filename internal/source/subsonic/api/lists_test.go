// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// halfReply is an answer that ends before its JSON does.
const halfReply = `{"subsonic-response":{"status":"ok",`

// threeGroups is a getArtists answer with three index groups in the server's order.
//
// The Beatles sorts under B because the server ignores the leading article, so it comes before
// Björk and the raw names are out of order. The # group comes last, although +44 sorts first by raw
// name. The answer holds fields gofi does not read, and one artist without an album count.
const threeGroups = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
	"openSubsonic":true,"artists":{"ignoredArticles":"The El La Los Las Le Les","index":[
		{"name":"A","artist":[
			{"id":"ar3","name":"Air","coverArt":"ar-ar3","albumCount":4,"artistImageUrl":"https://x/a.jpg"}
		]},
		{"name":"B","artist":[
			{"id":"ar1","name":"The Beatles","albumCount":13},
			{"id":"ar2","name":"Björk","albumCount":10}
		]},
		{"name":"#","artist":[
			{"id":"ar9","name":"+44"}
		]}
	]}}}`

// TestArtists covers getArtists being asked without a music folder, whose index groups are joined
// in the server's order rather than sorted again, and indexes without artists.
func TestArtists(t *testing.T) {
	t.Parallel()

	air := Artist{ID: "ar3", Name: "Air", AlbumCount: 4}
	beatles := Artist{ID: "ar1", Name: "The Beatles", AlbumCount: 13}
	bjork := Artist{ID: "ar2", Name: "Björk", AlbumCount: 10}
	plus44 := Artist{ID: "ar9", Name: "+44", AlbumCount: 0}

	// tests lists what the server answers and what Artists makes of it.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the list Artists returns.
		want []Artist
	}{
		{
			name: "groups joined in the server's order", body: threeGroups,
			want: []Artist{air, beatles, bjork, plus44},
		},
		{
			name: "one group",
			body: `{"subsonic-response":{"status":"ok","artists":{"index":[
				{"name":"B","artist":[{"id":"ar1","name":"The Beatles","albumCount":13},
				{"id":"ar2","name":"Björk","albumCount":10}]}]}}}`,
			want: []Artist{beatles, bjork},
		},
		{
			name: "empty index",
			body: `{"subsonic-response":{"status":"ok","artists":{"ignoredArticles":"The","index":[]}}}`,
			want: nil,
		},
		{
			name: "no index at all",
			body: `{"subsonic-response":{"status":"ok","artists":{"ignoredArticles":"The"}}}`,
			want: nil,
		},
		{
			name: "groups without artists",
			body: `{"subsonic-response":{"status":"ok","artists":{"index":[{"name":"A"},{"name":"B","artist":[]}]}}}`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getArtists", r.URL.Path)
				assert.NotContains(t, r.URL.Query(), "musicFolderId")
				subsonictest.WriteJSON(w, tt.body)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).Artists(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestScanStatus covers what getScanStatus says. It gives the count, whether a scan runs, and the
// time of the last scan where the server sends it.
func TestScanStatus(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers and what ScanStatus makes of it.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the status.
		want ScanStatus
	}{
		{
			name: "navidrome",
			body: `{"subsonic-response":{"status":"ok","scanStatus":{"scanning":false,"count":97099,
				"folderCount":7400,"lastScan":"2026-12-07T09:20:46.777Z"}}}`,
			want: ScanStatus{LastScan: "2026-12-07T09:20:46.777Z", Count: 97099, Scanning: false},
		},
		{
			name: "a server that sends the count alone, while it scans",
			body: `{"subsonic-response":{"status":"ok","scanStatus":{"scanning":true,"count":12}}}`,
			want: ScanStatus{LastScan: "", Count: 12, Scanning: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getScanStatus", r.URL.Path)
				subsonictest.WriteJSON(w, tt.body)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).ScanStatus(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestScanStatusLacked covers a server without getScanStatus. Each way such servers answer the call gives a
// [cause.NotFound] failure. A server that is down, that refuses the account, or that refuses every call keeps
// the kind of its own.
func TestScanStatusLacked(t *testing.T) {
	t.Parallel()

	// tests lists the answers.
	tests := []struct {
		// name names the case.
		name string
		// body is the answer's body.
		body string
		// status is its HTTP status.
		status int
		// want is the kind of the failure.
		want cause.Kind
	}{
		{name: "no status", body: `{"subsonic-response":{"status":"ok"}}`, status: http.StatusOK, want: cause.NotFound},
		{name: "a general error", body: failedReply(codeGeneric), status: http.StatusOK, want: cause.NotFound},
		{name: "not found", body: failedReply(codeNotFound), status: http.StatusOK, want: cause.NotFound},
		{name: "a web page", body: "<html></html>", status: http.StatusOK, want: cause.NotFound},
		{name: "half an answer", body: halfReply, status: http.StatusOK, want: cause.Unknown},
		{name: "no answer", body: "", status: http.StatusOK, want: cause.Unknown},
		{name: "HTTP 404", body: "", status: http.StatusNotFound, want: cause.NotFound},
		{name: "HTTP 501", body: "", status: http.StatusNotImplemented, want: cause.NotFound},
		{name: "HTTP 400", body: "", status: http.StatusBadRequest, want: cause.Unknown},
		{name: "HTTP 407", body: "", status: http.StatusProxyAuthRequired, want: cause.Unknown},
		{name: "HTTP 408", body: "", status: http.StatusRequestTimeout, want: cause.Unknown},
		{name: "HTTP 503", body: "", status: http.StatusServiceUnavailable, want: cause.ServerError},
		{name: "not allowed", body: failedReply(codeNotAuthorized), status: http.StatusOK, want: cause.Forbidden},
		{name: "signed out", body: failedReply(codeWrongCredentials), status: http.StatusOK, want: cause.SignIn},
		{name: "missing parameter", body: failedReply(10), status: http.StatusOK, want: cause.Unknown},
		{name: "older client", body: failedReply(20), status: http.StatusOK, want: cause.Unknown},
		{name: "older server", body: failedReply(30), status: http.StatusOK, want: cause.Unknown},
		{name: "trial over", body: failedReply(60), status: http.StatusOK, want: cause.Unknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)

				_, err := io.WriteString(w, tt.body)
				assert.NoError(t, err)
			})

			_, err := newClient(t, server, subsonictest.ServerPassword).ScanStatus(t.Context())
			assert.Equal(t, tt.want, cause.Of(err), "%+v", err)
		})
	}
}

// TestScanStatusCutShort covers an answer gofi cannot read to its end. A connection that drops halfway and a
// call that ends while the server sends give the failure to read the answer. The kind of the failure is not
// [cause.NotFound], since the server may have getScanStatus.
func TestScanStatusCutShort(t *testing.T) {
	t.Parallel()

	dropping := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(2*len(halfReply)))

		_, err := io.WriteString(w, halfReply)
		assert.NoError(t, err)
	})

	_, err := newClient(t, dropping, subsonictest.ServerPassword).ScanStatus(t.Context())
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NotErrorIs(t, err, errBadResponse)
	assert.Equal(t, cause.Unknown, cause.Of(err))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	stalling := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, writeErr := io.WriteString(w, halfReply)
		assert.NoError(t, writeErr)
		assert.NoError(t, http.NewResponseController(w).Flush())
		cancel()
		<-r.Context().Done()
	})

	_, err = newClient(t, stalling, subsonictest.ServerPassword).ScanStatus(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, cause.Unknown, cause.Of(err))
}

// failedReply returns the answer of a server that reports an error.
//
// Parameters:
//   - code: the Subsonic error code.
//
// Returns:
//   - string: the body.
func failedReply(code int) string {
	return fmt.Sprintf(`{"subsonic-response":{"status":"failed","error":{"code":%d,"message":"no"}}}`, code)
}

// TestArtistsLargeIndex covers a library of 12,000 artists across 24 groups arriving through one
// request and kept in the server's order.
func TestArtistsLargeIndex(t *testing.T) {
	t.Parallel()

	const (
		// groups is how many index letters the library spans.
		groups = 24
		// perGroup is how many artists each letter holds.
		perGroup = 500
	)

	var body strings.Builder

	body.WriteString(`{"subsonic-response":{"status":"ok","artists":{"index":[`)

	want := make([]Artist, 0, groups*perGroup)

	for group := range groups {
		if group > 0 {
			body.WriteString(",")
		}

		fmt.Fprintf(&body, `{"name":"%c","artist":[`, 'A'+group)

		for item := range perGroup {
			artist := Artist{
				ID:         fmt.Sprintf("ar%05d", len(want)),
				Name:       fmt.Sprintf("%c Artist %03d", 'A'+group, item),
				AlbumCount: item % 7,
			}

			if item > 0 {
				body.WriteString(",")
			}

			fmt.Fprintf(&body, `{"id":%q,"name":%q,"albumCount":%d}`, artist.ID, artist.Name, artist.AlbumCount)

			want = append(want, artist)
		}

		body.WriteString("]}")
	}

	body.WriteString("]}}}")

	var requests atomic.Int32

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		subsonictest.WriteJSON(w, body.String())
	})

	got, err := newClient(t, server, subsonictest.ServerPassword).Artists(t.Context())
	require.NoError(t, err)
	assert.Len(t, got, 12_000)
	assert.Equal(t, want, got)
	assert.Equal(t, int32(1), requests.Load(), "the whole index takes one request")
}

// TestArtistsErrors covers Artists passing on the Subsonic error envelope, a refused login, an HTTP
// failure, and a body that is not Subsonic JSON, and refusing an answer without the artist index,
// all with no artists beside the error.
func TestArtistsErrors(t *testing.T) {
	t.Parallel()

	// tests lists the failures a server can answer with and the error Artists returns.
	tests := []struct {
		// wantErr is the error Artists returns.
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
			body:    `{"subsonic-response":{"status":"failed","error":{"code":50,"message":"not authorized"}}}`,
			wantErr: source.ErrNotAllowed,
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
		{
			name: "no artist index", password: subsonictest.ServerPassword, status: http.StatusOK,
			body: `{"subsonic-response":{"status":"ok"}}`, wantErr: errBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			got, err := newClient(t, server, tt.password).Artists(t.Context())
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
		})
	}
}

// TestArtistsServerMessage covers a generic server error reaching the caller with the method, the
// server's code, and its message.
func TestArtistsServerMessage(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"database locked"}}}`)
	})

	_, err := newClient(t, server, subsonictest.ServerPassword).Artists(t.Context())

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "getArtists: server error 0: database locked", err.Error())
}

// TestAlbumListSorts covers the getAlbumList2 list requested for each album order and its type. The
// byYear list spans every year from 0 so that albums without a year are listed too, and the other
// lists send no years. The paging stays the caller's.
func TestAlbumListSorts(t *testing.T) {
	t.Parallel()

	// tests lists each order and the parameters it sends beyond the paging.
	tests := []struct {
		// want are the list parameters the server sees.
		want url.Values
		// sort is the order asked for.
		sort catalog.AlbumSort
	}{
		{sort: catalog.SortAdded, want: url.Values{"type": {"newest"}}},
		{sort: catalog.SortName, want: url.Values{"type": {"alphabeticalByName"}}},
		{sort: catalog.SortArtist, want: url.Values{"type": {"alphabeticalByArtist"}}},
		{sort: catalog.SortYear, want: url.Values{"type": {"byYear"}, "fromYear": {"0"}, "toYear": {"9999"}}},
		{sort: catalog.SortPlays, want: url.Values{"type": {"frequent"}}},
		{sort: catalog.SortRandom, want: url.Values{"type": {"random"}}},
	}

	for _, tt := range tests {
		t.Run(tt.sort.String(), func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				assert.Equal(t, "/rest/getAlbumList2", r.URL.Path)
				assert.Equal(t, "20", query.Get("offset"))
				assert.Equal(t, "5", query.Get("size"))

				for _, name := range []string{"type", "fromYear", "toYear"} {
					assert.Equal(t, tt.want.Get(name), query.Get(name), name)
				}

				subsonictest.WriteJSON(w, pageOfOne)
			})

			client := newClient(t, server, subsonictest.ServerPassword)
			albums, _, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: tt.sort}, 20, 5)
			require.NoError(t, err)
			require.Len(t, albums, 1)
			assert.Equal(t, "al1", albums[0].ID)
		})
	}
}

// TestAlbumListShelves covers a genre's albums, asked of the byGenre list, and a decade's, asked of
// the byYear list of its years, whatever order the query names.
func TestAlbumListShelves(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// query is the listing.
		query catalog.AlbumQuery
		// want are the list parameters it sends.
		want url.Values
	}{
		{
			query: catalog.AlbumQuery{Genre: "Trip hop", Sort: catalog.SortName},
			want:  url.Values{"type": {"byGenre"}, "genre": {"Trip hop"}},
		},
		{
			query: catalog.AlbumQuery{Decade: 1990, Sort: catalog.SortAdded},
			want:  url.Values{"type": {"byYear"}, "fromYear": {"1990"}, "toYear": {"1999"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.want.Get("type"), func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()

				for _, name := range []string{"type", "genre", "fromYear", "toYear"} {
					assert.Equal(t, tt.want.Get(name), query.Get(name), name)
				}

				subsonictest.WriteJSON(w, pageOfOne)
			})

			albums, _, err := newClient(t, server, subsonictest.ServerPassword).AlbumList(t.Context(), &tt.query, 0, 5)
			require.NoError(t, err)
			assert.Len(t, albums, 1)
		})
	}
}

// TestGenres covers the server's genres through getGenres, and a server that has none.
func TestGenres(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/getGenres", r.URL.Path)
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":{"genre":[`+
			`{"value":"Trip hop","albumCount":3,"songCount":30},{"value":"Jazz","songCount":4}]}}}`)
	})

	genres, err := newClient(t, server, subsonictest.ServerPassword).Genres(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []Genre{{Value: "Trip hop", AlbumCount: 3, SongCount: 30}, {Value: "Jazz", SongCount: 4}}, genres)

	none := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	})

	genres, err = newClient(t, none, subsonictest.ServerPassword).Genres(t.Context())
	require.NoError(t, err)
	assert.Nil(t, genres)
}

// TestAlbumListUnknownSort covers refusing a value that is no album order before any request, with
// an error that matches the contract's refusal and errors.ErrUnsupported.
func TestAlbumListUnknownSort(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		subsonictest.WriteJSON(w, pageOfOne)
	})

	client := newClient(t, server, subsonictest.ServerPassword)
	albums, total, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.AlbumSort(99)}, 0, 5)
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	require.ErrorContains(t, err, "AlbumSort(99)")
	assert.Nil(t, albums)
	assert.Zero(t, total)
	assert.Zero(t, calls.Load())
}

// TestAlbumListReversed covers the year list run the other way, which requests the years from 9999
// down to 0 so the newest come first, and the refusal of any other order run the other way before
// any request.
func TestAlbumListReversed(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		query := r.URL.Query()
		assert.Equal(t, []string{"byYear", "9999", "0"}, []string{query.Get("type"), query.Get("fromYear"), query.Get("toYear")})
		subsonictest.WriteJSON(w, pageOfOne)
	})

	client := newClient(t, server, subsonictest.ServerPassword)
	_, _, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortYear, Reversed: true}, 0, 5)
	require.NoError(t, err)

	_, _, err = client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortName, Reversed: true}, 0, 5)
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, int32(1), calls.Load(), "the refused order sends no request")
}

// TestAlbumPlayCount covers reading an album's play count from the list it arrives in, and an
// album the server sends without one.
func TestAlbumPlayCount(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","albumList2":{"album":[
			{"id":"al1","name":"Mezzanine","playCount":42},
			{"id":"al2","name":"Dummy"}
		]}}}`)
	})

	client := newClient(t, server, subsonictest.ServerPassword)
	albums, _, err := client.AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortPlays}, 0, 5)
	require.NoError(t, err)
	require.Len(t, albums, 2)
	assert.Equal(t, 42, albums[0].PlayCount)
	assert.Zero(t, albums[1].PlayCount)
}

// fiveSongs is the library the paging tests list, in the server's natural order.
var fiveSongs = []Song{
	{ID: "s1", Title: "Teardrop", Album: "Mezzanine", Artist: "Massive Attack", Track: 3, DiscNumber: 1},
	{ID: "s2", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack", Track: 1, DiscNumber: 1},
	{ID: "s3", Title: "Roads", Album: "Dummy", Artist: "Portishead", Track: 10, DiscNumber: 1},
	{ID: "s4", Title: "Glory Box", Album: "Dummy", Artist: "Portishead", Track: 11, DiscNumber: 1},
	{ID: "s5", Title: "Unfinished Sympathy", Album: "Blue Lines", Artist: "Massive Attack", Track: 5},
}

// libraryServer answers search3 with the page of the five test songs that songOffset and songCount
// select, after it checks the parameters every Songs call sends.
//
// Parameters:
//   - t: the test.
//   - check: inspects the query of each request before the server answers it.
//
// Returns:
//   - *Client: a client of the server.
func libraryServer(t *testing.T, check func(query url.Values)) *Client {
	t.Helper()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertListsSongs(t, r)

		query := r.URL.Query()
		check(query)

		offset, err := strconv.Atoi(query.Get("songOffset"))
		assert.NoError(t, err)

		count, err := strconv.Atoi(query.Get("songCount"))
		assert.NoError(t, err)

		start := min(max(offset, 0), len(fiveSongs))
		page := fiveSongs[start:min(start+max(count, 0), len(fiveSongs))]
		songs, err := json.Marshal(page)
		assert.NoError(t, err)

		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":`+string(songs)+`}}}`)
	})

	return newClient(t, server, subsonictest.ServerPassword)
}

// assertListsSongs checks that a request is the search3 call Songs makes, with the empty query sent
// as two double quotes and with artist and album counts of 0.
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
// also covers full pages, a short final page, and a page past the end of the library.
func TestSongsPaging(t *testing.T) {
	t.Parallel()

	// tests lists the page the caller asks for, what the server sees, and the songs the caller
	// gets.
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

// TestSongsWalk covers paging through the whole library with songOffset until a short page ends it,
// with every song arriving once and in the server's order.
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
// albums a server sends despite counts of 0 and cuts a page the server overfills. It also covers
// answers without songs.
func TestSongs(t *testing.T) {
	t.Parallel()

	teardrop := Song{
		ID: "s1", Title: "Teardrop", Album: "Mezzanine", Artist: "Massive Attack",
		DisplayAlbumArtist: "Massive Attack", Genre: "Trip-Hop", Suffix: "flac", ContentType: "audio/flac",
		Created: "2024-05-01T10:00:00Z",
		Size:    41_234_567, Duration: 330, Track: 3, DiscNumber: 1, Year: 1998, BitRate: 1000,
	}
	angel := Song{
		ID: "s2", Title: "Angel", Album: "Mezzanine", Artist: "Massive Attack",
		Suffix: "mp3", ContentType: "audio/mpeg", Duration: 379, Track: 1, DiscNumber: 1, Year: 1998,
	}

	// twoSongs is a search3 answer of two songs, with an artist and an album the server should not
	// have sent and song fields gofi does not read.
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

	// tests lists what the caller asks for, what the server answers, and what Songs makes of it.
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

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assertListsSongs(t, r)
				assert.Equal(t, strconv.Itoa(tt.count), r.URL.Query().Get("songCount"))
				subsonictest.WriteJSON(w, tt.body)
			})

			got, err := newClient(t, server, subsonictest.ServerPassword).Songs(t.Context(), 0, tt.count)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	assert.Equal(t, time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC), teardrop.Added())
	assert.True(t, angel.Added().IsZero(), "a song the server sends no date for has no time")
}

// TestSongsErrors covers Songs passing on the Subsonic error envelope, a refused login, an HTTP
// failure, and a body that is not Subsonic JSON, all with no songs beside the error.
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
		{
			name: "failed without an error", password: subsonictest.ServerPassword, status: http.StatusOK,
			body: `{"subsonic-response":{"status":"failed"}}`, wantErr: errBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			got, err := newClient(t, server, tt.password).Songs(t.Context(), 0, 10)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
		})
	}
}
