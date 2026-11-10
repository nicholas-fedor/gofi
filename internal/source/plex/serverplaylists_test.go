// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// TestServerPlaylists covers the pages of the audio playlists with the entry count and length the
// server gives, a page past the end, and a page refused before any request.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	page, err := server.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{{
		Source: plexKey, Ref: full, Title: "Playlist 3", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Playlist{{Source: plexKey, Ref: empty, Title: "Playlist 4"}}, page.Items)

	page, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: 5, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 2}, page)
	assert.Equal(t, [][2]string{{"0", "1"}, {"1", "5"}, {"5", "5"}}, pageAt(t, count, "/playlists"))

	before := count.total()

	_, err = server.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, before, count.total())
}

// TestServerPlaylistTracks covers:
//   - A playlist's tracks in playlist order, with the same refs, formats and gain data as the
//     albums' tracks.
//   - The entry without a file left out.
//   - An empty playlist.
//   - The refusals: a key that is not a rating key and a playlist the server does not have.
func TestServerPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	first, err := server.AlbumTracks(t.Context(), "320")
	require.NoError(t, err)
	second, err := server.AlbumTracks(t.Context(), "321")
	require.NoError(t, err)

	want := slices.Concat(first, second)
	slices.Reverse(want)

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Equal(t, want, tracks)
	assert.Equal(t, plexStreamed, tracks[0].Format)
	assert.Equal(t, plexAnalyzedSecond, tracks[0].Gain)

	tracks, err = server.PlaylistTracks(t.Context(), empty)
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "95")
	require.ErrorIs(t, err, pms.ErrNotFound)

	_, err = server.PlaylistTracks(t.Context(), "../93")
	require.ErrorIs(t, err, pms.ErrBadKey)
}

// TestServerPlaylistTracksPaged covers a playlist longer than one request holds, read in pages of
// 500 entries until its end.
func TestServerPlaylistTracksPaged(t *testing.T) {
	t.Parallel()

	// 251 albums of two tracks make 502 tracks, and the entry without a file makes 503 entries.
	server, count, _ := countedServer(t, [2]int{251, 0})
	full, _ := plextest.Playlist("3")

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Len(t, tracks, 502)
	assert.Equal(t, [][2]string{{"0", "500"}, {"500", "500"}}, pageAt(t, count, "/playlists/"+full+"/items"))
}

// endlessPages is a transport that answers every page of a playlist's entries full. It claims
// more entries than it ever sends. It answers every lookup of the entries with no files. It
// passes every other request on to the fake server.
type endlessPages struct {
	// next carries the other requests.
	next http.RoundTripper
	// page is the body of each page.
	page string
	// pages counts the pages asked for.
	pages atomic.Int64
}

// RoundTrip answers a page of entries or a lookup, or passes the request on.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the failure of a request passed on.
func (e *endlessPages) RoundTrip(req *http.Request) (*http.Response, error) {
	body := `{"MediaContainer":{"size":0}}`

	switch {
	case strings.HasSuffix(req.URL.Path, "/items"):
		e.pages.Add(1)

		body = e.page
	case strings.HasPrefix(req.URL.Path, "/library/metadata/"):
	default:
		return e.next.RoundTrip(req)
	}

	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Type", "application/json")
	_, _ = recorder.WriteString(body)

	return recorder.Result(), nil
}

// TestServerPlaylistTracksEndless covers a server that answers every page of a playlist full and
// claims more entries than it ever sends. The read stops after 200 requests of 500 entries, the
// 100,000 entries a playlist read holds at most, rather than asking forever.
func TestServerPlaylistTracksEndless(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")

	entry := `{"ratingKey":"7","type":"track","title":"t"}`
	endless := &endlessPages{
		next: count.next,
		page: fmt.Sprintf(`{"MediaContainer":{"size":%d,"totalSize":1000000000,"Metadata":[%s]}}`,
			plexEntries, strings.TrimSuffix(strings.Repeat(entry+",", plexEntries), ",")),
		pages: atomic.Int64{},
	}
	count.next = endless

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Empty(t, tracks, "entries without a file are left out")
	assert.Equal(t, int64(200), endless.pages.Load())
}

// TestServerPlaylistArt covers a playlist's image. Before a listing, it is asked for as the
// playlist's own thumbnail, which the fake has none of. Afterwards, it is the composite the
// listing named. An album's thumbnail is unchanged.
func TestServerPlaylistArt(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	checkArt(t, server, []artCase{{album: full, wantErr: source.ErrNoArt, noArt: true}})

	_, err := server.Playlists(t.Context(), catalog.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: full, wantType: "image/png", want: plextest.Thumb(full)},
		{album: empty, wantType: "image/png", want: plextest.Thumb(empty)},
		{album: "320", wantType: "image/png", want: plextest.Thumb("320")},
	})
}

// TestServerPlaylistsRenewToken covers the server refusing the stored token during a playlist
// listing and while reading a playlist's tracks. gofi looks the server's current token up on
// plex.tv once and keeps it. Both calls carry on.
func TestServerPlaylistsRenewToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	fake.Expire()

	page, err := listPlaylists(ctx, server, catalog.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)

	full, _ := plextest.Playlist("3")

	tracks, err := playlistTracks(ctx, server, full)
	require.NoError(t, err)
	assert.Len(t, tracks, 4)
	assert.Equal(t, 1, fake.Lookups(), "the token is looked up once")

	token, err := creds.Get(ctx, secrets.Item(acct.ID, tv.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the new server token is kept")
}
