// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// The paths of the Plex calls the tests count.
const (
	// plexSections lists the music libraries.
	plexSections = "/library/sections/all"
	// plexFirst lists the albums of the first music library.
	plexFirst = "/library/sections/3/all"
	// plexSecond lists the albums of the second music library.
	plexSecond = "/library/sections/4/all"
	// plexKey is the source key of the Plex server the browse tests connect to.
	plexKey = "plex:2"
)

// badKey is what the failure for a ref that is not a Plex key says.
const badKey = "not a Plex key"

// The formats and gain data of the fake Plex's tracks, which are all 16-bit FLAC at 44.1 kHz and
// 1,011 kbps.
var (
	// plexListed is a track's format as listings give it, which is the codec and the bitrate,
	// without the streams that give the bit depth and sample rate.
	plexListed = audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 1011}
	// plexStreamed is a track's format as the track's own metadata gives it, with its streams.
	plexStreamed = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	// plexAnalyzed is the gain data of an album's first track as the loudness analysis on its
	// streams gives it, which the fake sends as text.
	plexAnalyzed = audio.Gain{
		TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
	// plexAnalyzedSecond is the gain data of an album's second track. The fake sets its track gain
	// 1 dB lower than the first's, so each track's details are its own.
	plexAnalyzedSecond = audio.Gain{
		TrackGain: -8.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
)

// countedServer starts a fake Plex whose two music libraries hold sizes albums and connects to it,
// through a client that counts requests.
//
// Parameters:
//   - t: the test.
//   - sizes: the album count of each music library.
//
// Returns:
//   - *server: the connected server, keyed plex:2.
//   - *counter: the requests sent.
//   - *plextest.Fake: the fake, such as for moving a track's file.
func countedServer(t *testing.T, sizes [2]int) (*server, *counter, *plextest.Fake) {
	t.Helper()

	fake := plextest.New(t, 0, sizes)
	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: fake.URL(), Server: accounts.KindPlex, ID: 2,
		Extra: map[string]string{tv.ExtraClient: "client-1", tv.ExtraMachine: plextest.Machine, tv.ExtraTV: fake.URL()},
	}
	fields := map[string]secrets.Secret{
		tv.FieldToken: secrets.New(fake.ServerToken()), tv.FieldAccount: secrets.New("account-token-1"),
	}

	server, err := newServer(&acct, fields, secretstest.NewMemory(), client)
	require.NoError(t, err)

	return server, count, fake
}

// pageAt reads the start and size of each counted listing of path.
//
// Parameters:
//   - t: the test.
//   - count: the counted requests.
//   - path: the listing's path.
//
// Returns:
//   - [][2]string: the start and size of each listing, in order.
func pageAt(t *testing.T, count *counter, path string) [][2]string {
	t.Helper()

	pages := make([][2]string, 0, count.calls(path))

	for _, sent := range count.sent(path) {
		query, err := url.ParseQuery(sent)
		require.NoError(t, err)

		pages = append(pages, [2]string{query.Get("X-Plex-Container-Start"), query.Get("X-Plex-Container-Size")})
	}

	return pages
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

// listArtists asks a server for a page of its artists, through [source.ArtistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists.
//   - error: a failure that says the server does not offer the listing, when it does not list its
//     artists, or the listing's failure.
func listArtists(ctx context.Context, server source.Server, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	artists, ok := server.(source.ArtistBrowser)
	if !ok {
		return catalog.Page[catalog.Artist]{}, errNotListed
	}

	return artists.Artists(ctx, catalog.ArtistQuery{Offset: query.Offset, Limit: query.Limit})
}

// errNotListed is the failure of a listing call on a server that does not offer the listing.
var errNotListed = errors.New("the server does not offer the listing")

// listTracks asks a server for a page of its tracks, through [source.TrackBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the tracks.
//   - error: a failure that says the server does not offer the listing, when it does not list its
//     tracks, or the listing's failure.
func listTracks(ctx context.Context, server source.Server, query catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	tracks, ok := server.(source.TrackBrowser)
	if !ok {
		return catalog.Page[catalog.Track]{}, errNotListed
	}

	return tracks.Tracks(ctx, catalog.TrackQuery{Offset: query.Offset, Limit: query.Limit})
}

// listPlaylists asks a server for a page of its playlists, through [source.PlaylistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the playlists.
//   - error: a failure that says the server does not offer the listing, when it does not list its
//     playlists, or the listing's failure.
func listPlaylists(
	ctx context.Context, server source.Server, query catalog.PlaylistQuery,
) (catalog.Page[catalog.Playlist], error) {
	lists, ok := server.(source.PlaylistBrowser)
	if !ok {
		return catalog.Page[catalog.Playlist]{}, errNotListed
	}

	return lists.Playlists(ctx, query)
}

// playlistTracks asks a server for a playlist's tracks, through [source.PlaylistBrowser].
//
// Parameters:
//   - ctx: bounds the call.
//   - server: the server.
//   - playlist: the playlist's Ref.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: a failure that says the server does not offer the listing, when it does not list its
//     playlists, or the listing's failure.
func playlistTracks(ctx context.Context, server source.Server, playlist string) ([]catalog.Track, error) {
	lists, ok := server.(source.PlaylistBrowser)
	if !ok {
		return nil, errNotListed
	}

	return lists.PlaylistTracks(ctx, playlist)
}

// connect opens the server of an account from its stored credential fields.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - *server: the server.
//   - error: the credentials failure, or the [Open] failure.
func connect(ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client) (*server, error) {
	var built *server

	conn := accounts.Serve(ctx, acct, "", nil, creds, func(stored map[string]secrets.Secret) (source.Server, error) {
		srv, err := newServer(acct, stored, creds, client)
		if err != nil {
			return nil, err
		}

		built = srv

		return srv, nil
	})
	if conn.Err != nil {
		return nil, conn.Err
	}

	return built, nil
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

// artCase is one album whose cover a test fetches, and what the fetch gives.
type artCase struct {
	// wantErr is the failure the fetch matches, or nil.
	wantErr error
	// wantText is what the failure says, or "" when wantErr says what it is.
	wantText string
	// album is the album's Ref.
	album string
	// wantType is the media type of the cover on success.
	wantType string
	// want is the cover on success.
	want []byte
	// noArt reports whether the failure says the album has no cover art.
	noArt bool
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

		if tt.wantText != "" {
			require.ErrorContains(t, err, tt.wantText, tt.album)
			assert.Equal(t, tt.noArt, errors.Is(err, source.ErrNoArt), tt.album)
			assert.Nil(t, body, tt.album)

			continue
		}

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

// reportedAt is when the plays the report tests send started.
var reportedAt = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)

// errUnreachable is the transport failure of every request sent through the transport that
// never answers.
var errUnreachable = errors.New("no route to the server")

// statusServer starts a server that returns one HTTP status for every request, closed when the test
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

// unreachableClient returns an HTTP client for remote sources that fails every request without
// sending it.
//
// Returns:
//   - *http.Client: the client. It fails every request as having no route to the server.
func unreachableClient() *http.Client {
	client := httpx.NewClient()
	client.Transport = unreachable{}

	return client
}

// unreachable is an HTTP transport for a server that never answers, such as when it or the network
// is down.
type unreachable struct{}

// RoundTrip fails the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: always nil.
//   - error: a transport failure that says there is no route to the server.
func (unreachable) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close()
	}

	return nil, errUnreachable
}
