// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestAlbumList covers paging through getAlbumList2. It covers the parameters sent and their
// clamping. The total comes from the lower-case x-total-count header Navidrome sends, or is
// unknown without one. It also covers short and empty pages and a page the server overfills.
func TestAlbumList(t *testing.T) {
	t.Parallel()

	mezzanine := Album{
		ID: "al1", Name: "Mezzanine", Artist: "Massive Attack", ArtistID: "ar1", Genre: "Trip Hop",
		Created: "2024-05-01T10:00:00Z", Year: 1998, SongCount: 11, Duration: 3800,
	}
	dummy := Album{
		ID: "al2", Name: "Dummy", Artist: "Portishead", ArtistID: "ar2",
		Year: 1994, SongCount: 11, Duration: 2940,
	}

	// tests lists what the caller asks for and what the server answers. It also lists what
	// AlbumList makes of it.
	tests := []struct {
		// name names the case.
		name string
		// total is the x-total-count header the server sends, or "" for none.
		total string
		// body is the server's answer.
		body string
		// wantOffset and wantSize are the offset and page size the server sees.
		wantOffset, wantSize string
		// want is the page AlbumList returns.
		want []Album
		// offset and size are what the caller asks for.
		offset, size int
		// wantTotal is the total AlbumList returns.
		wantTotal int
	}{
		{
			name: "full page with a total", total: "120", body: pageOfTwo, offset: 0, size: 2,
			wantOffset: "0", wantSize: "2", want: []Album{mezzanine, dummy}, wantTotal: 120,
		},
		{
			name: "no total header", total: "", body: pageOfTwo, offset: 0, size: 2,
			wantOffset: "0", wantSize: "2", want: []Album{mezzanine, dummy}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "total that is not a number", total: "lots", body: pageOfTwo, offset: 0, size: 2,
			wantOffset: "0", wantSize: "2", want: []Album{mezzanine, dummy}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "negative total", total: "-3", body: pageOfTwo, offset: 0, size: 2,
			wantOffset: "0", wantSize: "2", want: []Album{mezzanine, dummy}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "short page at the end", total: "101", body: pageOfOne, offset: 100, size: 100,
			wantOffset: "100", wantSize: "100", want: []Album{mezzanine}, wantTotal: 101,
		},
		{
			name: "page past the end", total: "101", body: `{"subsonic-response":{"status":"ok","albumList2":{}}}`,
			offset: 200, size: 100, wantOffset: "200", wantSize: "100", want: nil, wantTotal: 101,
		},
		{
			name: "empty album array", total: "0",
			body:   `{"subsonic-response":{"status":"ok","albumList2":{"album":[]}}}`,
			offset: 0, size: 100, wantOffset: "0", wantSize: "100", want: nil, wantTotal: 0,
		},
		{
			name: "no list at all", total: "", body: `{"subsonic-response":{"status":"ok"}}`, offset: 0, size: 100,
			wantOffset: "0", wantSize: "100", want: nil, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "size below one asks for one", total: "", body: pageOfOne, offset: 0, size: 0,
			wantOffset: "0", wantSize: "1", want: []Album{mezzanine}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "size above the limit asks for 500", total: "", body: pageOfTwo, offset: 0, size: 1000,
			wantOffset: "0", wantSize: "500", want: []Album{mezzanine, dummy}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "negative offset starts at the top", total: "", body: pageOfOne, offset: -5, size: 10,
			wantOffset: "0", wantSize: "10", want: []Album{mezzanine}, wantTotal: catalog.TotalUnknown,
		},
		{
			name: "overfilled page is cut to size", total: "2", body: pageOfTwo, offset: 0, size: 1,
			wantOffset: "0", wantSize: "1", want: []Album{mezzanine}, wantTotal: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				assert.Equal(t, "/rest/getAlbumList2", r.URL.Path)
				assert.Equal(t, listNewest, query.Get("type"))
				assert.Equal(t, tt.wantOffset, query.Get("offset"))
				assert.Equal(t, tt.wantSize, query.Get("size"))

				if tt.total != "" {
					w.Header()["x-total-count"] = []string{tt.total}
				}

				subsonictest.WriteJSON(w, tt.body)
			})

			albums, total, err := newClient(t, server, subsonictest.ServerPassword).AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortAdded}, tt.offset, tt.size)
			require.NoError(t, err)
			assert.Equal(t, tt.want, albums)
			assert.Equal(t, tt.wantTotal, total)
		})
	}
}

// TestAlbum covers reading an album with its songs kept in the server's order. Each song has
// the bitrate and the album ID the server reports for it. It also covers an album with no songs,
// and responses that leave the album out.
func TestAlbum(t *testing.T) {
	t.Parallel()

	mezzanine := Album{
		ID: "al1", Name: "Mezzanine", Artist: "Massive Attack", ArtistID: "ar1",
		Year: 1998, SongCount: 3, Duration: 1031,
	}

	// tests lists what the server answers for album al1 and what Album makes of it.
	tests := []struct {
		// wantErr is the error Album returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// wantSongs describes the songs Album returns in order, as disc.track, ID, bitrate and album
		// ID. The album ID is - for a song without one.
		wantSongs []string
		// want is the album that Album returns.
		want Album
	}{
		{
			name: "songs in the server's order",
			body: `{"subsonic-response":{"status":"ok","album":{"id":"al1","name":"Mezzanine",
				"artist":"Massive Attack","artistId":"ar1","year":1998,"songCount":3,"duration":1031,"song":[
				{"id":"s9","title":"Angel","discNumber":1,"track":1,"duration":379,"suffix":"flac","bitRate":1011,
					"albumId":"al1"},
				{"id":"s2","title":"Risingson","discNumber":1,"track":2,"duration":298,"suffix":"flac","bitRate":987,
					"albumId":"al1"},
				{"id":"s5","title":"Teardrop","discNumber":2,"track":1,"duration":354,"suffix":"flac"}
			]}}}`,
			want: mezzanine, wantSongs: []string{"1.1 s9 1011 al1", "1.2 s2 987 al1", "2.1 s5 0 -"}, wantErr: nil,
		},
		{
			name: "album without songs",
			body: `{"subsonic-response":{"status":"ok","album":{"id":"al1","name":"Mezzanine",
				"artist":"Massive Attack","artistId":"ar1","year":1998,"songCount":3,"duration":1031}}}`,
			want: mezzanine, wantSongs: []string{}, wantErr: nil,
		},
		{
			name: "no album", body: `{"subsonic-response":{"status":"ok"}}`,
			want: Album{}, wantSongs: []string{}, wantErr: errBadResponse,
		},
		{
			name: "songs without the album",
			body: `{"subsonic-response":{"status":"ok","album":{"song":[{"id":"s9","title":"Angel"}]}}}`,
			want: Album{}, wantSongs: []string{}, wantErr: errBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getAlbum", r.URL.Path)
				assert.Equal(t, "al1", r.URL.Query().Get("id"))
				subsonictest.WriteJSON(w, tt.body)
			})

			album, songs, err := newClient(t, server, subsonictest.ServerPassword).Album(t.Context(), "al1")
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, album)

			got := make([]string, 0, len(songs))
			for i := range songs {
				got = append(got, fmt.Sprintf("%d.%d %s %d %s", songs[i].DiscNumber, songs[i].Track, songs[i].ID,
					songs[i].BitRate, cmp.Or(songs[i].AlbumID, "-")))
			}

			assert.Equal(t, tt.wantSongs, got)
		})
	}
}

// TestAlbumLength covers converting an album's length in seconds, and the lengths that read as
// unknown: none, a negative one, and one too long for a duration, which would otherwise wrap.
func TestAlbumLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Hour+3*time.Minute+20*time.Second, Album{Duration: 3800}.Length())
	assert.Zero(t, Album{}.Length())
	assert.Zero(t, Album{Duration: -1}.Length())
	assert.Zero(t, Album{Duration: math.MaxInt}.Length())
}

// TestAlbumAdded covers reading when the server added an album, with fractional seconds or an
// offset. It also covers the zero time for a missing or malformed date.
func TestAlbumAdded(t *testing.T) {
	t.Parallel()

	added := time.Date(2023, time.March, 10, 2, 19, 35, 0, time.UTC)
	assert.Equal(t, added.Add(784818075), Album{Created: "2023-03-10T02:19:35.784818075Z"}.Added().UTC())
	assert.Equal(t, added, Album{Created: "2023-03-10T03:19:35+01:00"}.Added().UTC())
	assert.Zero(t, Album{}.Added())
	assert.Zero(t, Album{Created: "10 March 2023"}.Added())
}

// TestArtist covers listing every album of an artist in the server's order. It also covers an
// artist with no albums and an answer that leaves the artist out.
func TestArtist(t *testing.T) {
	t.Parallel()

	heligoland := Album{
		ID: "al3", Name: "Heligoland", Artist: "Massive Attack", ArtistID: "ar1",
		Year: 2010, SongCount: 10, Duration: 3280,
	}
	mezzanine := Album{
		ID: "al1", Name: "Mezzanine", Artist: "Massive Attack", ArtistID: "ar1", Genre: "Trip Hop",
		Created: "2024-05-01T10:00:00Z", Year: 1998, SongCount: 11, Duration: 3800,
	}

	// tests lists what the server answers for artist ar1 and what Artist makes of it.
	tests := []struct {
		// wantErr is the error Artist returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the list Artist returns.
		want []Album
	}{
		{
			name: "every album",
			body: `{"subsonic-response":{"status":"ok","artist":{"id":"ar1","name":"Massive Attack","albumCount":2,
				"album":[
					{"id":"al3","name":"Heligoland","artist":"Massive Attack","artistId":"ar1","year":2010,
					 "songCount":10,"duration":3280},
					{"id":"al1","name":"Mezzanine","artist":"Massive Attack","artistId":"ar1","year":1998,
					 "songCount":11,"duration":3800,"genre":"Trip Hop","created":"2024-05-01T10:00:00Z"}
				]}}}`,
			want: []Album{heligoland, mezzanine}, wantErr: nil,
		},
		{
			name:    "artist without albums",
			body:    `{"subsonic-response":{"status":"ok","artist":{"id":"ar1","name":"Massive Attack","albumCount":0}}}`,
			want:    nil,
			wantErr: nil,
		},
		{
			name: "no artist", body: `{"subsonic-response":{"status":"ok"}}`, want: nil, wantErr: errBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getArtist", r.URL.Path)
				assert.Equal(t, "ar1", r.URL.Query().Get("id"))
				subsonictest.WriteJSON(w, tt.body)
			})

			albums, err := newClient(t, server, subsonictest.ServerPassword).Artist(t.Context(), "ar1")
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, albums)
		})
	}
}

// TestSong covers one song through getSong, with its play count and the date an OpenSubsonic
// server says it was last played, and an answer without the song.
func TestSong(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers for song s1 and what Song makes of it.
	tests := []struct {
		// wantErr is the error Song returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the song that Song returns.
		want Song
	}{
		{
			name: "open subsonic",
			body: `{"subsonic-response":{"status":"ok","song":{"id":"s1","title":"Teardrop","playCount":8,
				"played":"2023-03-26T22:27:46Z"}}}`,
			want: Song{ID: "s1", Title: "Teardrop", PlayCount: 8, Played: "2023-03-26T22:27:46Z"},
		},
		{
			name: "plain subsonic",
			body: `{"subsonic-response":{"status":"ok","song":{"id":"s1","title":"Teardrop","playCount":3}}}`,
			want: Song{ID: "s1", Title: "Teardrop", PlayCount: 3},
		},
		{name: "no song", body: `{"subsonic-response":{"status":"ok"}}`, wantErr: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getSong", r.URL.Path)
				assert.Equal(t, "s1", r.URL.Query().Get("id"))
				subsonictest.WriteJSON(w, tt.body)
			})

			song, err := newClient(t, server, subsonictest.ServerPassword).Song(t.Context(), "s1")
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, song)
		})
	}
}

// TestBrowseErrors covers each browse call passing on the Subsonic error envelope, a refused
// login, an HTTP failure and a body that is not Subsonic JSON. Each call returns empty results
// beside the error.
func TestBrowseErrors(t *testing.T) {
	t.Parallel()

	// calls runs each browse call and reports whether its results are empty.
	calls := map[string]func(ctx context.Context, client *Client) (bool, error){
		"AlbumList": func(ctx context.Context, client *Client) (bool, error) {
			albums, total, err := client.AlbumList(ctx, &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, 10)

			return albums == nil && total == 0, err
		},
		"Album": func(ctx context.Context, client *Client) (bool, error) {
			album, songs, err := client.Album(ctx, "al1")

			return album == Album{} && songs == nil, err
		},
		"Artist": func(ctx context.Context, client *Client) (bool, error) {
			albums, err := client.Artist(ctx, "ar1")

			return albums == nil, err
		},
		"Song": func(ctx context.Context, client *Client) (bool, error) {
			song, err := client.Song(ctx, "s1")

			return song.ID == "" && song.PlayCount == 0, err
		},
	}

	// tests lists the failures a server can answer with and the error each call returns.
	tests := []struct {
		// wantErr is the error every call returns.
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
			name: "item not found", password: subsonictest.ServerPassword, status: http.StatusOK,
			body:    `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`,
			wantErr: ErrNotFound,
		},
		{
			name: "refused login", password: "wrong", status: http.StatusOK, body: "", wantErr: errBadCredentials,
		},
		{
			name: "not authorized", password: subsonictest.ServerPassword, status: http.StatusOK,
			body:    `{"subsonic-response":{"status":"failed","error":{"code":50,"message":"not allowed"}}}`,
			wantErr: source.ErrNotAllowed,
		},
		{
			name: "HTTP failure", password: subsonictest.ServerPassword, status: http.StatusInternalServerError, body: "boom",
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
			client := newClient(t, server, tt.password)

			for name, call := range calls {
				empty, err := call(t.Context(), client)
				require.ErrorIs(t, err, tt.wantErr, name)
				assert.True(t, empty, "%s returns empty results with the error", name)
			}
		})
	}
}

// TestAlbumListServerMessage covers a generic server error reaching the caller with the
// server's code and message, such as Navidrome's answer to a list type it does not know.
func TestAlbumListServerMessage(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"type 'random' not implemented"}}}`)
	})

	_, _, err := newClient(t, server, subsonictest.ServerPassword).AlbumList(t.Context(), &catalog.AlbumQuery{Sort: catalog.SortRandom}, 0, 10)

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 0, apiErr.Code)
	assert.Equal(t, "getAlbumList2: server error 0: type 'random' not implemented", err.Error())
	require.NotErrorIs(t, err, ErrNotFound)
}
