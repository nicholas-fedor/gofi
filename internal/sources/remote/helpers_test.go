// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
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

// fakeLibrary is what the fake server holds. Tests change it between syncs.
type fakeLibrary struct {
	// lastScan is the scan time getScanStatus reports, or "" to report none.
	lastScan string
	// songs is how many songs the server holds.
	songs int
	// scanning reports a scan in progress.
	scanning bool
	// mu guards the fields.
	mu sync.Mutex
}

// set changes what the server holds.
//
// Parameters:
//   - songs: the song count.
//   - lastScan: the scan time.
//   - scanning: whether a scan is running.
func (l *fakeLibrary) set(songs int, lastScan string, scanning bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.songs, l.lastScan, l.scanning = songs, lastScan, scanning
}

// get returns what the server holds.
//
// Returns:
//   - int: the song count.
//   - string: the scan time.
//   - bool: whether a scan is running.
func (l *fakeLibrary) get() (int, string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.songs, l.lastScan, l.scanning
}

// navidrome is a fake server with songCount songs, paged like search3, that reports no scan
// state.
//
// Parameters:
//   - t: the test.
//   - songCount: how many songs the server holds.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T, songCount int) *httptest.Server {
	t.Helper()

	lib := &fakeLibrary{lastScan: "", songs: songCount, scanning: false, mu: sync.Mutex{}}

	return scanningServer(t, lib)
}

// scanningServer is a fake server serving lib, including its scan state.
//
// Parameters:
//   - t: the test.
//   - lib: what the server holds.
//
// Returns:
//   - *httptest.Server: the server.
func scanningServer(t *testing.T, lib *fakeLibrary) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")

		if query.Get("apiKey") != testKey {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		songCount, lastScan, scanning := lib.get()

		switch r.URL.Path {
		case "/rest/getScanStatus":
			if lastScan == "" {
				_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":0,"message":"no"}}}`))

				return
			}

			_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","scanStatus":{"lastScan":%q,"scanning":%t}}}`,
				lastScan, scanning)
		case "/rest/ping":
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","type":"navidrome","serverVersion":"0.53"}}`))
		case "/rest/search3":
			offset, _ := strconv.Atoi(query.Get("songOffset"))
			count, _ := strconv.Atoi(query.Get("songCount"))

			body := `{"subsonic-response":{"status":"ok","searchResult3":{"song":[`
			var bodySb70 strings.Builder
			for i := offset; i < min(offset+count, songCount); i++ {
				if i > offset {
					bodySb70.WriteString(",")
				}

				fmt.Fprintf(&bodySb70, `{"id":"s%d","title":"Song %d","album":"Album","artist":"Band",`+
					`"suffix":"flac","duration":60,"created":"2024-05-01T10:00:00Z"}`, i, i)
			}
			body += bodySb70.String()

			_, _ = w.Write([]byte(body + `]}}}`))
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
	acct := accounts.Account{Kind: KindSubsonic, Name: "home", URL: url}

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
