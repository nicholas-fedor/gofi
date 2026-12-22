// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// The fake Jellyfin server's user, and the source key of the server the tests connect to.
const (
	// serverKey is the source key of the connected server.
	serverKey = "jellyfin:7"
)

var (
	// fakeAdded is when the fake server added every album.
	fakeAdded = time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	// fakeFormat is the format of every track on the fake server, as its streams give it. That is a
	// 24-bit FLAC at 96 kHz and 2,304 kbps.
	fakeFormat = audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2304}
	// fakeGain is the gain data of every track on the fake server, with its own normalization gain
	// and its album's. It has no peaks, which the server does not send.
	fakeGain = audio.Gain{TrackGain: -7.1, AlbumGain: -6.5, TrackGainKnown: true, AlbumGainKnown: true}
)

// connected starts a fake server holding catalog and connects to it with token, through a client
// that counts requests.
//
// Parameters:
//   - t: the test.
//   - served: the fake server's catalog.
//   - token: the access token to connect with.
//
// Returns:
//   - *server: the connected server, keyed "jellyfin:7".
//   - *counter: the requests sent.
func connected(t *testing.T, served jellyfintest.Catalog, token string) (*server, *counter) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(served.Serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: "device-1"},
	}

	server, err := newServer(&acct, map[string]secrets.Secret{fieldToken: secrets.New(token)}, client, api.StreamContainers)
	require.NoError(t, err)

	return server, count
}

// sourceOf returns the playback source of the server at an address, signed in as the user
// [jellyfintest.NewServer] knows with that server's token and device.
//
// Parameters:
//   - t: the test.
//   - url: the server address.
//   - client: the HTTP client the source calls the server through.
//
// Returns:
//   - *player: the source.
func sourceOf(t *testing.T, url string, client *http.Client) *player {
	t.Helper()

	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: url, ID: 7,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: jellyfintest.ServerDevice},
	}
	fields := map[string]secrets.Secret{fieldToken: secrets.New(jellyfintest.ServerToken)}

	server, err := newServer(&acct, fields, client, api.StreamContainers)
	require.NoError(t, err)

	played, ok := server.Source().(*player)
	require.True(t, ok)

	return played
}

// jellyfinFixture opens a database and adds one Jellyfin source for the server at an address. The
// source is signed in as user-1 with one access token.
//
// Parameters:
//   - t: the test.
//   - url: the server address.
//   - token: the stored access token.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func jellyfinFixture(t *testing.T, url, token string) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: url, Server: accounts.KindJellyfin,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: "device-1"},
	}

	added := accountstest.Add(t, db, creds, &acct, map[string]secrets.Secret{
		fieldToken: secrets.New(token),
	})

	return db, creds, added
}

// counter is an HTTP transport that counts requests by path before sending them on, so tests can
// check what an operation costs the server. It fails the requests to the paths it is told to
// refuse.
type counter struct {
	// next sends the requests.
	next http.RoundTripper
	// paths counts the requests by URL path.
	paths map[string]int
	// queries keeps the query string of every request, by URL path, in order.
	queries map[string][]string
	// refused holds the URL paths whose requests fail.
	refused map[string]bool
	// mu guards paths, queries, and refused.
	mu sync.Mutex
}

// RoundTrip counts a request and then fails it when its path is refused or sends it on.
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

// openStore opens an empty database in the test's directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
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

// refs returns the refs of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the refs, which are empty when there are no albums.
func refs(albums []catalog.Album) []string {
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
//   - []string: the refs, which are empty when there are no artists.
func artistRefs(artists []catalog.Artist) []string {
	out := make([]string, 0, len(artists))

	for i := range artists {
		out = append(out, artists[i].Ref)
	}

	return out
}

// trackRefs returns the refs of tracks, in order.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the refs, which are empty when there are no tracks.
func trackRefs(tracks []catalog.Track) []string {
	out := make([]string, 0, len(tracks))

	for i := range tracks {
		out = append(out, tracks[i].Ref)
	}

	return out
}

// checkArt fetches the cover of each case's album from fetcher and checks the result.
//
// Parameters:
//   - t: the test.
//   - fetcher: the server.
//   - cases: the albums and what each fetch gives.
func checkArt(t *testing.T, fetcher source.ArtFetcher, cases []artCase) {
	t.Helper()

	for _, tt := range cases {
		body, mediaType, err := fetcher.Art(t.Context(), tt.album)

		if tt.wantErr != nil {
			require.ErrorIs(t, err, tt.wantErr, tt.album)
			assert.Equal(t, tt.noArt, errors.Is(err, source.ErrNoArt), tt.album)
			assert.Nil(t, body, tt.album)

			continue
		}

		require.NoError(t, err, tt.album)

		cover, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		assert.Equal(t, tt.want, cover, tt.album)
		assert.Equal(t, tt.wantType, mediaType, tt.album)
	}
}

// artCase is one album whose cover a test fetches, and what the fetch gives.
type artCase struct {
	// wantErr is the failure the fetch matches, or nil.
	wantErr error
	// album is the album's Ref.
	album string
	// wantType is the media type of the cover on success.
	wantType string
	// want is the cover on success.
	want []byte
	// noArt reports whether the failure says the album has no cover art.
	noArt bool
}

// reportedAt is when the plays the report tests send started.
var reportedAt = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
