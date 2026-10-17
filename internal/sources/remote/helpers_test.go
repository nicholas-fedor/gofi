// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// counter is an HTTP transport that counts requests by path before sending them on, so tests
// can check what an operation costs the server. It fails the requests to the paths it is told
// to refuse, as a server that went away mid-operation would.
type counter struct {
	// next sends the requests.
	next http.RoundTripper
	// paths counts the requests by URL path.
	paths map[string]int
	// queries keeps the query string of every request, by URL path, in order.
	queries map[string][]string
	// refused holds the URL paths whose requests fail.
	refused map[string]bool
	// mu guards paths, queries and refused.
	mu sync.Mutex
}

// countingClient returns an HTTP client for remote sources that counts its requests.
//
// Returns:
//   - *http.Client: the client.
//   - *counter: the counts.
func countingClient() (*http.Client, *counter) {
	client := httpx.NewClient()
	count := &counter{
		next: client.Transport, paths: map[string]int{}, queries: map[string][]string{}, refused: map[string]bool{},
		mu: sync.Mutex{},
	}

	client.Transport = count

	return client, count
}

// RoundTrip counts a request, then fails it when its path is refused or sends it on.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the refusal or the transport failure.
func (c *counter) RoundTrip(req *http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.paths[req.URL.Path]++
	c.queries[req.URL.Path] = append(c.queries[req.URL.Path], req.URL.RawQuery)
	refused := c.refused[req.URL.Path]
	c.mu.Unlock()

	if refused {
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, errors.New("connection refused")
	}

	return c.next.RoundTrip(req)
}

// calls returns how many requests went to path.
//
// Parameters:
//   - path: the URL path.
//
// Returns:
//   - int: the count.
func (c *counter) calls(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.paths[path]
}

// refuse makes the requests to path fail from now on.
//
// Parameters:
//   - path: the URL path.
func (c *counter) refuse(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.refused[path] = true
}

// sent returns the query strings of the requests that went to path, in order.
//
// Parameters:
//   - path: the URL path.
//
// Returns:
//   - []string: the query strings.
func (c *counter) sent(path string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.queries[path]...)
}

// total returns how many requests were sent.
//
// Returns:
//   - int: the count.
func (c *counter) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	sum := 0
	for _, count := range c.paths {
		sum += count
	}

	return sum
}

// testKey is the API key the fake server accepts.
const testKey = "key-123"

// errNotListed is the failure of a listing call on a server that does not offer the listing.
var errNotListed = errors.New("the server does not offer the listing")

// recorder collects registered sources.
type recorder map[string]sources.Source

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - src: the source.
func (r recorder) Register(name string, src sources.Source) {
	r[name] = src
}

// navidrome is a fake Navidrome that takes only [testKey] and answers pings, closed when the
// test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.URL.Query().Get("apiKey") != testKey:
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))
		case r.URL.Path == "/rest/ping":
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","type":"navidrome","serverVersion":"0.53"}}`))
		default:
			http.NotFound(w, r)
		}
	}))

	t.Cleanup(server.Close)

	return server
}

// fixture opens a database and adds one Subsonic source for server, keyed by an API key.
//
// Parameters:
//   - t: the test.
//   - url: the server address.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func fixture(t *testing.T, url string) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "home", URL: url}

	added, err := accounts.Add(t.Context(), db, creds, &acct, map[string]secrets.Secret{"apikey": secrets.New(testKey)})
	require.NoError(t, err)

	return db, creds, added
}

// refs returns the refs of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the refs, empty when there are no albums.
func refs(albums []sources.Album) []string {
	out := make([]string, 0, len(albums))

	for i := range albums {
		out = append(out, albums[i].Ref)
	}

	return out
}

// artistRefs returns the refs of artists, in order.
//
// Parameters:
//   - artists: the artists.
//
// Returns:
//   - []string: the refs, empty when there are no artists.
func artistRefs(artists []sources.Artist) []string {
	out := make([]string, 0, len(artists))

	for i := range artists {
		out = append(out, artists[i].Ref)
	}

	return out
}

// listArtists asks a server for a page of its artists, through [sources.ArtistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists.
//   - error: [errNotListed] when the server does not list its artists, or the listing's failure.
func listArtists(ctx context.Context, server sources.Server, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	artists, ok := server.(sources.ArtistBrowser)
	if !ok {
		return sources.Page[sources.Artist]{}, errNotListed
	}

	return artists.Artists(ctx, query)
}

// listTracks asks a server for a page of its tracks, through [sources.TrackBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the tracks.
//   - error: [errNotListed] when the server does not list its tracks, or the listing's failure.
func listTracks(ctx context.Context, server sources.Server, query sources.ListQuery) (sources.Page[sources.Track], error) {
	tracks, ok := server.(sources.TrackBrowser)
	if !ok {
		return sources.Page[sources.Track]{}, errNotListed
	}

	return tracks.Tracks(ctx, query)
}

// listPlaylists asks a server for a page of its playlists, through [sources.PlaylistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists.
//   - error: [errNotListed] when the server does not list its playlists, or the listing's
//     failure.
func listPlaylists(
	ctx context.Context, server sources.Server, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	lists, ok := server.(sources.PlaylistBrowser)
	if !ok {
		return sources.Page[sources.Playlist]{}, errNotListed
	}

	return lists.Playlists(ctx, query)
}

// playlistTracks asks a server for a playlist's tracks, through [sources.PlaylistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - playlist: the playlist's Ref.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: [errNotListed] when the server does not list its playlists, or the listing's
//     failure.
func playlistTracks(ctx context.Context, server sources.Server, playlist string) ([]sources.Track, error) {
	lists, ok := server.(sources.PlaylistBrowser)
	if !ok {
		return nil, errNotListed
	}

	return lists.PlaylistTracks(ctx, playlist)
}

// trackRefs returns the refs of tracks, in order.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the refs, empty when there are no tracks.
func trackRefs(tracks []sources.Track) []string {
	out := make([]string, 0, len(tracks))

	for i := range tracks {
		out = append(out, tracks[i].Ref)
	}

	return out
}

// numbered returns the IDs of the albums numbered from first up to end, such as al3.
//
// Parameters:
//   - prefix: the IDs' prefix.
//   - first: the first number.
//   - end: the number after the last.
//
// Returns:
//   - []string: the IDs.
func numbered(prefix string, first, end int) []string {
	out := make([]string, 0, end-first)

	for number := first; number < end; number++ {
		out = append(out, prefix+strconv.Itoa(number))
	}

	return out
}

// serverCalls returns one of each call of a connected server that sends it a request, opening a
// track through its playback source included.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server.
//
// Returns:
//   - map[string]func() error: the calls by name.
func serverCalls(ctx context.Context, server sources.Server) map[string]func() error {
	return map[string]func() error{
		"describe": func() error {
			_, err := server.Describe(ctx)

			return err
		},
		"albums": func() error {
			_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2})

			return err
		},
		"album tracks": func() error {
			_, err := server.AlbumTracks(ctx, "320")

			return err
		},
		"search": func() error {
			_, err := server.Search(ctx, "album", 5)

			return err
		},
		"artists": func() error {
			_, err := listArtists(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"tracks": func() error {
			_, err := listTracks(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"playlists": func() error {
			_, err := listPlaylists(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"playlist tracks": func() error {
			// Plex refuses a key that is not all digits before any request, so the ref is one.
			_, err := playlistTracks(ctx, server, "320")

			return err
		},
		"open": func() error {
			_, err := server.Source().Open(ctx, "330")

			return err
		},
		"art": func() error {
			_, _, err := server.Art(ctx, "320")

			return err
		},
	}
}

// statusServer starts a server that answers every request with status, closed when the test
// ends.
//
// Parameters:
//   - t: the test.
//   - status: the HTTP status of every response.
//
// Returns:
//   - string: the server's address.
func statusServer(t *testing.T, status int) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)

	return server.URL
}

// subsonicAnswering returns how a sign-in case connects to a Subsonic server that answers every
// request with status and the JSON body, as a server or the proxy in front of it refuses the
// credentials.
//
// Parameters:
//   - status: the HTTP status of every response.
//   - body: the JSON body of every response, or "" for none.
//
// Returns:
//   - func(t *testing.T) (secrets.Store, accounts.Account, *http.Client): the connect function.
func subsonicAnswering(status int, body string) func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
	return func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
		t.Helper()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)

		_, creds, acct := fixture(t, server.URL)

		return creds, acct, httpx.NewClient()
	}
}

// subsonicError returns the body of a Subsonic error response with code.
//
// Parameters:
//   - code: the Subsonic error code, such as 40 for a wrong password.
//
// Returns:
//   - string: the JSON body.
func subsonicError(code int) string {
	return fmt.Sprintf(`{"subsonic-response":{"status":"failed","error":{"code":%d,"message":"refused"}}}`, code)
}

// unreachableClient returns an HTTP client for remote sources whose requests never reach a
// server.
//
// Returns:
//   - *http.Client: the client, failing every request with [errUnreachable].
func unreachableClient() *http.Client {
	client := httpx.NewClient()
	client.Transport = unreachable{}

	return client
}

// unreachable is an HTTP transport for a server that never answers, as when it or the network
// is down.
type unreachable struct{}

// errUnreachable is the transport failure of every request sent through [unreachable].
var errUnreachable = errors.New("no route to the server")

// RoundTrip fails the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: always nil.
//   - error: [errUnreachable].
func (unreachable) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close()
	}

	return nil, errUnreachable
}

// subsonicFake starts a fake Subsonic server holding catalog, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//
// Returns:
//   - string: the server's address.
func subsonicFake(t *testing.T, catalog subsonicCatalog) string {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	return fake.URL
}
