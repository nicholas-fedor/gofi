// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// starServer is a fake Subsonic server that takes star and unstar calls, as a form where it has the
// formPost extension, and lists two starred songs, one without an ID, an album, and an artist.
type starServer struct {
	// calls records each star and unstar call's method and parameters, in order.
	calls []url.Values
	// mu guards calls.
	mu sync.Mutex
	// form reports whether the server has the formPost extension.
	form bool
}

// newStarServer starts a fake server that keeps stars and connects to it.
//
// Parameters:
//   - t: the test.
//   - form: whether the server has the formPost extension.
//
// Returns:
//   - *server: the connected server.
//   - *starServer: the fake.
func newStarServer(t *testing.T, form bool) (*server, *starServer) {
	t.Helper()

	fake := &starServer{calls: nil, mu: sync.Mutex{}, form: form}

	served := httptest.NewServer(fake)
	t.Cleanup(served.Close)

	client, _ := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: served.URL, Server: "navidrome", ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}, client)
	require.NoError(t, err)

	return server, fake
}

// ServeHTTP answers getOpenSubsonicExtensions, star, unstar, and getStarred2.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (s *starServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		http.Error(w, "bad form", http.StatusBadRequest)

		return
	}

	method := strings.TrimPrefix(r.URL.Path, "/rest/")

	switch method {
	case "getOpenSubsonicExtensions":
		if s.form {
			subsonictest.WriteReply(w, "openSubsonicExtensions", []map[string]any{{"name": formPost, "versions": []int{1}}})

			return
		}

		subsonictest.WriteReply(w, "error", map[string]any{"code": 0, "message": "not OpenSubsonic"})
	case "star", "unstar":
		s.mu.Lock()
		s.calls = append(s.calls, url.Values{
			"method": {method + " " + r.Method}, "id": r.Form["id"], "albumId": r.Form["albumId"],
			"artistId": r.Form["artistId"],
		})
		s.mu.Unlock()
		subsonictest.WriteReply(w, "starred", nil)
	case "getStarred2":
		subsonictest.WriteReply(w, "starred2", map[string]any{
			"artist": []map[string]any{{"id": "ar1", "name": "Massive Attack", "albumCount": 5}},
			"album": []map[string]any{{
				"id": "al1", "name": "Mezzanine", "artist": "Massive Attack", "artistId": "ar1",
				"starred": "2026-12-02T10:00:00Z",
			}},
			"song": []map[string]any{
				{"id": "s1", "title": "Angel", "album": "Mezzanine", "albumId": "al1", "starred": "2026-12-03T10:00:00Z"},
				{"id": "", "title": "Unplayable"},
			},
		})
	default:
		http.NotFound(w, r)
	}
}

// sent returns the star and unstar calls the fake took.
//
// Returns:
//   - []url.Values: the calls.
func (s *starServer) sent() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]url.Values(nil), s.calls...)
}

// TestServerStars covers starring and unstarring in one call each.
//
// That call is a form where the server takes one. It also covers the starred songs, albums, and
// artists listed as the source's items with the time each was starred. A song without an ID is left
// out.
func TestServerStars(t *testing.T) {
	t.Parallel()

	for _, form := range []bool{true, false} {
		t.Run(map[bool]string{true: "form", false: "query"}[form], func(t *testing.T) {
			t.Parallel()

			server, fake := newStarServer(t, form)
			require.Same(t, server, server.Stars())

			refs := source.StarRefs{Tracks: []string{"s1"}, Albums: []string{"al1"}, Artists: []string{"ar1"}}
			require.NoError(t, server.Star(t.Context(), refs))
			require.NoError(t, server.Unstar(t.Context(), source.StarRefs{Tracks: nil, Albums: nil, Artists: []string{"ar1"}}))

			verb := map[bool]string{true: http.MethodPost, false: http.MethodGet}[form]
			sent := fake.sent()
			require.Len(t, sent, 2)
			assert.Equal(t, "star "+verb, sent[0].Get("method"))
			assert.Equal(t, []string{"s1"}, sent[0]["id"])
			assert.Equal(t, []string{"al1"}, sent[0]["albumId"])
			assert.Equal(t, []string{"ar1"}, sent[0]["artistId"])
			assert.Equal(t, "unstar "+verb, sent[1].Get("method"))
			assert.Empty(t, sent[1]["id"])

			starred, err := server.Starred(t.Context())
			require.NoError(t, err)
			require.Len(t, starred.Tracks, 1, "the song without an ID cannot play")
			assert.Equal(t, "s1", starred.Tracks[0].Item.Ref)
			assert.Equal(t, serverKey, starred.Tracks[0].Item.Source)
			assert.Equal(t, time.Date(2026, time.December, 3, 10, 0, 0, 0, time.UTC), starred.Tracks[0].At.UTC())
			require.Len(t, starred.Albums, 1)
			assert.Equal(t, catalog.Album{
				Source: serverKey, Ref: "al1", Title: "Mezzanine", SortTitle: "", Artist: "Massive Attack", ArtistRef: "ar1",
				Genre: "", Added: time.Time{}, Year: 0, Tracks: 0, Duration: 0,
			}, starred.Albums[0].Item)
			require.Len(t, starred.Artists, 1)
			assert.Equal(t, "Massive Attack", starred.Artists[0].Item.Name)
			assert.Zero(t, starred.Artists[0].At, "a star without a date")
		})
	}
}
