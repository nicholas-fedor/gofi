// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// endlessPages is a transport that returns each page of a playlist's entries full, claiming more
// entries than it ever sends. It returns no files for each lookup of the entries. It passes every
// other request on to the fake server.
type endlessPages struct {
	// next carries the other requests.
	next http.RoundTripper
	// page is the body of each page.
	page string
	// pages counts the pages asked for.
	pages atomic.Int64
}

// TestServerPlaylists covers the pages of the audio playlists with the entry count and length the
// server gives, a page past the end, and a page refused before any request.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 1, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{{
		Source: plexKey, Ref: full, Title: "Playlist 3", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Playlist{{Source: plexKey, Ref: empty, Title: "Playlist 4"}}, page.Items)

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 5, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)
	assert.Equal(t, catalog.Page[catalog.Playlist]{Items: []catalog.Playlist{}, Total: 2}, page)
	assert.Equal(t, [][2]string{{"0", "1"}, {"1", "5"}, {"5", "5"}}, pageAt(t, count, "/playlists"))

	before := count.total()

	_, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: catalog.PlaylistName})
	require.ErrorIs(t, err, catalog.ErrBadListQuery)
	assert.Equal(t, before, count.total())
}

// TestPlaylistSmart covers a playlist the server fills from a media query, which is listed as
// smart, and a plain one.
func TestPlaylistSmart(t *testing.T) {
	t.Parallel()

	server := &server{key: plexKey}

	smart := server.playlist(&pms.Metadata{RatingKey: "1", Title: "Fairly Recent", Smart: true})
	assert.True(t, smart.Smart)
	assert.False(t, smart.ReadOnly)

	plain := server.playlist(&pms.Metadata{RatingKey: "2", Title: "Background", Smart: false})
	assert.False(t, plain.Smart)
}

// TestServerPlaylistOrders covers the orders a Plex server's playlists list in, which are the
// newest first, by title, and the latest change first. The server sorts each page by the sort
// parameter that gofi sends.
//
// An order the server's playlists do not list in is refused before any request.
func TestServerPlaylistOrders(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}, playlistSorts())

	server, count, _ := countedServer(t, [2]int{2, 0})
	third, _ := plextest.Playlist("3")
	fourth, _ := plextest.Playlist("4")

	// tests lists each order with the sort it sends and the refs it lists.
	tests := []struct {
		// sort is the sort parameter the listing sends.
		sort string
		// want are the refs in order.
		want []string
		// order is what the page is asked for in.
		order catalog.PlaylistSort
	}{
		{order: catalog.PlaylistAdded, sort: "addedAt:desc", want: []string{fourth, third}},
		{order: catalog.PlaylistName, sort: "titleSort", want: []string{third, fourth}},
		{order: catalog.PlaylistChanged, sort: "updatedAt:desc", want: []string{third, fourth}},
	}

	for i, tt := range tests {
		page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: tt.order})
		require.NoError(t, err)

		refs := make([]string, 0, len(page.Items))
		for i := range page.Items {
			refs = append(refs, page.Items[i].Ref)
		}

		assert.Equal(t, tt.want, refs, tt.order.String())

		sent, err := url.ParseQuery(count.sent("/playlists")[i])
		require.NoError(t, err)
		assert.Equal(t, tt.sort, sent.Get("sort"), tt.order.String())
	}

	before := count.total()

	_, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistSourceOrder})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
	assert.Equal(t, before, count.total())
}

// TestServerPlaylistsByCount covers the most entries first, which gofi sorts from every playlist
// the server lists by title, read in pages of 500. The server's later playlist by title has more
// entries, so it comes first.
func TestServerPlaylistsByCount(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{0, 2})
	third, _ := plextest.Playlist("3")
	fourth, _ := plextest.Playlist("4")

	page, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)

	refs := make([]string, 0, len(page.Items))
	for i := range page.Items {
		refs = append(refs, page.Items[i].Ref)
	}

	assert.Equal(t, []string{fourth, third}, refs)
	assert.Positive(t, page.Items[0].Count)
	assert.Zero(t, page.Items[1].Count)

	sent, err := url.ParseQuery(count.sent("/playlists")[0])
	require.NoError(t, err)
	assert.Equal(t, "titleSort", sent.Get("sort"), "the server lists them by title")
	assert.Equal(t, [][2]string{{"0", "500"}}, pageAt(t, count, "/playlists"))

	page, err = server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 1, Limit: 5, Sort: catalog.PlaylistTracks})
	require.NoError(t, err)
	assert.Equal(t, []string{third}, []string{page.Items[0].Ref}, "a page cut from the sorted listing")
}

// TestServerPlaylistTracks covers:
//   - A playlist's tracks in playlist order, with the same refs, formats, and gain data as the
//     albums' tracks.
//   - The entry without a file left out.
//   - An empty playlist.
//   - A key that is not a rating key and a playlist the server does not have, both of which are
//     refused.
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
	require.ErrorContains(t, err, badKey)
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

// TestServerPlaylistTracksEndless covers a server that returns every page of a playlist full and
// claims more entries than it ever sends. The read stops after 200 requests of 500 entries, which
// is the 100,000 entries a playlist read takes at most.
func TestServerPlaylistTracksEndless(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")

	entry := `{"ratingKey":"7","type":"track","title":"t"}`
	endless := &endlessPages{
		next: count.next,
		page: fmt.Sprintf(`{"MediaContainer":{"size":%d,"totalSize":1000000000,"Metadata":[%s]}}`,
			plexPage, strings.TrimSuffix(strings.Repeat(entry+",", plexPage), ",")),
		pages: atomic.Int64{},
	}
	count.next = endless

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Empty(t, tracks, "entries without a file are left out")
	assert.Equal(t, int64(200), endless.pages.Load())
}

// TestServerPlaylistArt covers a playlist's image. Before a listing, it is asked for as the
// playlist's own thumbnail, which the fake has none of, and afterwards as the composite the listing
// named. An album's thumbnail is unchanged.
func TestServerPlaylistArt(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	checkArt(t, server, []artCase{{album: full, wantErr: source.ErrNoArt, noArt: true}})

	_, err := server.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistName})
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: full, wantType: "image/png", want: plextest.Thumb(full)},
		{album: empty, wantType: "image/png", want: plextest.Thumb(empty)},
		{album: "320", wantType: "image/png", want: plextest.Thumb("320")},
	})
}

// TestServerPlaylistsRenewToken covers the server refusing the stored token during a playlist
// listing and while reading a playlist's tracks. gofi looks the server's current token up on
// plex.tv once and keeps it, and both calls carry on.
func TestServerPlaylistsRenewToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	_, creds, acct := fixture(t, fake)
	ctx := t.Context()

	server, err := connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	fake.Expire()

	page, err := listPlaylists(ctx, server, catalog.PlaylistQuery{Offset: 0, Limit: 5, Sort: catalog.PlaylistName})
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

// TestKeepPlaylistArt covers the playlist images kept from listings. A page of part of the listing
// adds to those kept. A listing of every playlist replaces them, so a playlist no longer listed is
// forgotten.
func TestKeepPlaylistArt(t *testing.T) {
	t.Parallel()

	s := &server{playlistArt: map[string]string{}}

	s.keepPlaylistArt(catalog.Page[pms.Metadata]{Items: []pms.Metadata{
		{RatingKey: "1", Thumb: "/one"}, {RatingKey: "2", Composite: "/two"},
	}, Total: 3}, 0)
	s.keepPlaylistArt(catalog.Page[pms.Metadata]{Items: []pms.Metadata{{RatingKey: "3", Thumb: "/three"}}, Total: 3}, 2)
	assert.Equal(t, map[string]string{"1": "/one", "2": "/two", "3": "/three"}, s.playlistArt)

	s.keepPlaylistArt(catalog.Page[pms.Metadata]{Items: []pms.Metadata{{RatingKey: "2", Composite: "/two"}}, Total: 1}, 0)
	assert.Equal(t, map[string]string{"2": "/two"}, s.playlistArt, "a listing of every playlist forgets the rest")
}
