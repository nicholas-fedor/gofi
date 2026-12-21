// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// favoriteServer is a fake Jellyfin server that marks and unmarks favorites, refusing the item
// gone, and lists a favorite track, one without an ID, an album, and an artist.
type favoriteServer struct {
	// requests records each mark's method and path, in order.
	requests []string
	// mu guards requests.
	mu sync.Mutex
}

// newFavoriteServer starts a fake server that keeps favorites and connects to it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *server: the connected server.
//   - *favoriteServer: the fake.
func newFavoriteServer(t *testing.T) (*server, *favoriteServer) {
	t.Helper()

	fake := &favoriteServer{requests: nil, mu: sync.Mutex{}}

	served := httptest.NewServer(fake)
	t.Cleanup(served.Close)

	client, _ := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: served.URL, ID: 7,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: "device-1"},
	}

	server, err := newServer(&acct, map[string]secrets.Secret{fieldToken: secrets.New("token")}, client, api.StreamContainers)
	require.NoError(t, err)

	return server, fake
}

// ServeHTTP answers the marks of favorites and the listing of them.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *favoriteServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/Items" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"TotalRecordCount":4,"Items":[
			{"Id":"a1","Name":"Angel","Type":"Audio","Album":"Mezzanine","AlbumId":"al1"},
			{"Id":"","Name":"Unplayable","Type":"Audio"},
			{"Id":"al1","Name":"Mezzanine","Type":"MusicAlbum","AlbumArtist":"Massive Attack"},
			{"Id":"ar1","Name":"Massive Attack","Type":"MusicArtist"}]}`))

		return
	}

	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.mu.Unlock()

	if r.URL.Path == "/UserFavoriteItems/gone" {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"IsFavorite":true}`))
}

// sent returns the marks the fake took.
//
// Returns:
//   - []string: each mark's method and path.
func (f *favoriteServer) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.requests...)
}

// TestServerStars covers the server's favorites. Marking or unmarking takes one request per item,
// for tracks, then albums, then artists, and stops at the first failure. The favorites come back as
// the source's items with no time of the mark. A track without an ID is left out.
func TestServerStars(t *testing.T) {
	t.Parallel()

	server, fake := newFavoriteServer(t)
	require.Same(t, server, server.Stars())

	refs := source.StarRefs{Tracks: []string{"a1"}, Albums: []string{"al1"}, Artists: []string{"ar1"}}
	require.NoError(t, server.Star(t.Context(), refs))
	require.NoError(t, server.Unstar(t.Context(), source.StarRefs{Tracks: nil, Albums: []string{"al1"}, Artists: nil}))

	err := server.Star(t.Context(), source.StarRefs{Tracks: []string{"gone", "a2"}, Albums: nil, Artists: nil})
	require.ErrorIs(t, err, api.ErrNotFound)

	assert.Equal(t, []string{
		"POST /UserFavoriteItems/a1", "POST /UserFavoriteItems/al1", "POST /UserFavoriteItems/ar1",
		"DELETE /UserFavoriteItems/al1", "POST /UserFavoriteItems/gone",
	}, fake.sent(), "the mark stops at the item that fails")

	starred, err := server.Starred(t.Context())
	require.NoError(t, err)
	require.Len(t, starred.Tracks, 1, "the track without an ID cannot play")
	assert.Equal(t, "a1", starred.Tracks[0].Item.Ref)
	assert.Equal(t, "al1", starred.Tracks[0].Item.AlbumRef)
	assert.Zero(t, starred.Tracks[0].At)
	require.Len(t, starred.Albums, 1)
	assert.Equal(t, "Massive Attack", starred.Albums[0].Item.Artist)
	require.Len(t, starred.Artists, 1)
	assert.Equal(t, "ar1", starred.Artists[0].Item.Ref)
}
