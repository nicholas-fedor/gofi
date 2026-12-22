// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// feedServer is a fake podcast host. It serves one feed at /feed.xml with an entity tag and a
// Last-Modified time. It answers a request that sends them back with 304 Not Modified, and counts
// the requests.
type feedServer struct {
	// server is the HTTP server.
	server *httptest.Server
	// body is the feed.
	body string
	// etag is the feed's entity tag.
	etag string
	// status replaces the answer with an error status when set.
	status int
	// requests counts the feed's requests.
	requests int
	// conditional counts the requests that sent the validators back.
	conditional int
	// mu guards every field but server.
	mu sync.Mutex
}

// lastModified is the Last-Modified time the fake sends.
const lastModified = "Sat, 10 Oct 2026 08:00:00 GMT"

// rssFeed is an RSS feed with iTunes tags. It has two episodes with audio, newest first, and an
// item without audio.
const rssFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd">
<channel>
  <title>Song Exploder</title>
  <itunes:author>Hrishikesh Hirway</itunes:author>
  <itunes:image href="https://cdn.example/cover.jpg"/>
  <item>
    <title>Bonobo - Kerala</title>
    <guid>se-200</guid>
    <pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>18:30</itunes:duration>
    <description><![CDATA[<p>Simon Green on <b>Kerala</b>.</p><p>Second &amp; last.</p>]]></description>
    <enclosure url="%[1]s/audio/200.mp3" length="17760000" type="audio/mpeg"/>
  </item>
  <item>
    <title>Björk - Hyperballad</title>
    <guid>se-199</guid>
    <pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:02:03</itunes:duration>
    <itunes:summary>An older episode.</itunes:summary>
    <enclosure url="%[1]s/audio/199.m4a" length="0" type="audio/x-m4a"/>
  </item>
  <item>
    <title>A blog post</title>
    <guid>post-1</guid>
  </item>
</channel>
</rss>`

// newFeedServer starts a fake podcast host that serves the body it is given until the test ends, in
// which each %[1]s verb becomes its own address.
//
// Parameters:
//   - t: the test.
//   - body: the feed.
//
// Returns:
//   - *feedServer: the host.
func newFeedServer(t *testing.T, body string) *feedServer {
	t.Helper()

	feeds := &feedServer{server: nil, body: body, etag: `"v1"`, status: 0, requests: 0, conditional: 0, mu: sync.Mutex{}}
	feeds.server = httptest.NewServer(http.HandlerFunc(feeds.serve))
	t.Cleanup(feeds.server.Close)

	return feeds
}

// URL returns the feed's address.
//
// Returns:
//   - string: the address.
func (f *feedServer) URL() string {
	return f.server.URL + "/feed.xml"
}

// counts returns how many requests came and how many of them were conditional.
//
// Returns:
//   - int: how many requests came.
//   - int: how many were conditional.
func (f *feedServer) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.requests, f.conditional
}

// set replaces the feed and its entity tag.
//
// Parameters:
//   - body: the feed.
//   - etag: its entity tag.
func (f *feedServer) set(body, etag string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.body, f.etag = body, etag
}

// fail makes the feed answer with status.
//
// Parameters:
//   - status: the HTTP status.
func (f *feedServer) fail(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.status = status
}

// serve answers a request for the feed.
//
// Parameters:
//   - w: receives the answer.
//   - r: the request.
func (f *feedServer) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.URL.Path != "/feed.xml" {
		http.NotFound(w, r)

		return
	}

	f.requests++

	if f.status != 0 {
		w.WriteHeader(f.status)

		return
	}

	if r.Header.Get("If-None-Match") == f.etag && r.Header.Get("If-Modified-Since") == lastModified {
		f.conditional++

		w.WriteHeader(http.StatusNotModified)

		return
	}

	w.Header().Set("ETag", f.etag)
	w.Header().Set("Last-Modified", lastModified)
	w.Header().Set("Content-Type", "application/rss+xml")
	_, _ = fmt.Fprintf(w, f.body, f.server.URL)
}

// privateHost is a fake host of a private podcast, whose feed answers only with the token:
//   - in the query string at /feed.xml.
//   - in the path at /p/<token>/feed.xml.
//   - as the password of basic auth at /auth.xml.
//
// Its audio and cover art answer only with the token in their query strings, and counts the feed's
// requests.
type privateHost struct {
	// server is the HTTP server.
	server *httptest.Server
	// body is the feed, whose %[1]s verbs become the host's address and %[2]s the token.
	body string
	// status replaces the feed's answer with an error status when set.
	status int
	// requests counts the feed's requests.
	requests int
	// mu guards body, status, and requests.
	mu sync.Mutex
}

// testToken is the private feeds' token. Nothing but the secrets store may hold it.
const testToken = "tok-7f3a91c2e5"

// privateFeed is a private podcast's feed, with cover art and two episodes. The newest is first,
// and its addresses include the token. The older episode has no GUID and no image of its own.
const privateFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Members Only</title><itunes:author>Gofi Radio</itunes:author>
  <itunes:image href="%[1]s/cover.jpg?sig=%[2]s"/>
  <item><title>Bonus Two</title><guid>mo-2</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:image href="%[1]s/bonus.jpg?sig=%[2]s"/>
    <enclosure url="%[1]s/audio/2.mp3?sig=%[2]s" type="audio/mpeg"/></item>
  <item><title>Bonus One</title><pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/audio/1.mp3?sig=%[2]s" type="audio/mpeg"/></item>
</channel></rss>`

// newPrivateHost starts a fake host of a private podcast, closed when the test ends. It serves a
// feed with cover art and two episodes whose addresses include the token.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *privateHost: the host.
func newPrivateHost(t *testing.T) *privateHost {
	t.Helper()

	host := &privateHost{server: nil, body: privateFeed, status: 0, requests: 0, mu: sync.Mutex{}}
	host.server = httptest.NewServer(http.HandlerFunc(host.serve))
	t.Cleanup(host.server.Close)

	return host
}

// QueryURL returns the feed's address with the token in its query string.
//
// Returns:
//   - string: the address.
func (h *privateHost) QueryURL() string {
	return h.server.URL + "/feed.xml?token=" + testToken
}

// PathURL returns the feed's address with the token in its path.
//
// Returns:
//   - string: the address.
func (h *privateHost) PathURL() string {
	return h.server.URL + "/p/" + testToken + "/feed.xml"
}

// AuthURL returns the feed's address with the token as the password of its user info.
//
// Returns:
//   - string: the address.
func (h *privateHost) AuthURL() string {
	return strings.Replace(h.server.URL, "http://", "http://member:"+testToken+"@", 1) + "/auth.xml"
}

// Requests returns how many requests the feed got.
//
// Returns:
//   - int: the count.
func (h *privateHost) Requests() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.requests
}

// set replaces the feed.
//
// Parameters:
//   - body: the feed.
func (h *privateHost) set(body string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.body = body
}

// fail makes the feed answer with status.
//
// Parameters:
//   - status: the HTTP status.
func (h *privateHost) fail(status int) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.status = status
}

// serve answers a request for the feed, the audio, or the cover art.
//
// Parameters:
//   - w: receives the answer.
//   - r: the request.
func (h *privateHost) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	_, password, _ := r.BasicAuth()
	feed := (r.URL.Path == "/feed.xml" && r.URL.Query().Get("token") == testToken) ||
		r.URL.Path == "/p/"+testToken+"/feed.xml" || (r.URL.Path == "/auth.xml" && password == testToken)

	switch {
	case feed && h.status != 0:
		h.requests++

		w.WriteHeader(h.status)
	case feed:
		h.requests++

		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprintf(w, h.body, h.server.URL, testToken)
	case r.URL.Query().Get("sig") == testToken:
		_, _ = w.Write([]byte("audio"))
	default:
		http.NotFound(w, r)
	}
}

// useMemory gives a library an in-memory secrets store, which it opens as a session does, and whose
// open fails while the store is down.
//
// Parameters:
//   - lib: the library.
//
// Returns:
//   - *secretstest.Memory: the store.
func useMemory(lib *Library) *secretstest.Memory {
	creds := secretstest.NewMemory()
	shareMemory(lib, creds)

	return creds
}

// shareMemory gives a library an in-memory secrets store another library uses too. The library
// opens it as a session does, and the open fails while the store is down.
//
// Parameters:
//   - lib: the library.
//   - creds: the store.
func shareMemory(lib *Library, creds *secretstest.Memory) {
	lib.UseSecrets(func(ctx context.Context) (secrets.Store, error) {
		err := creds.Check(ctx)
		if err != nil {
			return nil, err
		}

		return creds, nil
	})
}

// rowsHold reports whether any column of any row of the podcasts and episodes holds text.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - text: the text, such as a token.
//
// Returns:
//   - bool: whether a row holds it.
func rowsHold(t *testing.T, db *store.Store, text string) bool {
	t.Helper()

	var count int

	require.NoError(t, db.Read().QueryRowContext(t.Context(), `SELECT
		(SELECT count(*) FROM podcasts WHERE instr(feed_url || title || author || image_url || etag ||
			last_modified, ?) > 0) +
		(SELECT count(*) FROM episodes WHERE instr(guid || title || enclosure_url || enclosure_type ||
			description || image_url, ?) > 0)`, text, text).Scan(&count))

	return count > 0
}

// newStore opens an empty database in a temporary directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	return db
}

// addFeed adds the feed of a fake host to a new library.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - feeds: the host.
//
// Returns:
//   - *Library: the library.
//   - Podcast: the podcast added.
func addFeed(t *testing.T, db *store.Store, feeds *feedServer) (*Library, Podcast) {
	t.Helper()

	lib := NewLibrary(db, httpx.NewClient())

	podcast, err := lib.Add(t.Context(), feeds.URL())
	require.NoError(t, err)

	return lib, podcast
}

// rssWith returns an RSS feed titled title whose items are given as title=guid pairs, newest first,
// each with an MP3 enclosure.
//
// Parameters:
//   - title: the podcast's title.
//   - items: the episodes, as title=guid.
//
// Returns:
//   - string: the feed, in which each %[1]s verb becomes the host's address.
func rssWith(title string, items ...string) string {
	var b strings.Builder

	b.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>` + title + `</title>`)

	for i, item := range items {
		name, guid, _ := strings.Cut(item, "=")
		fmt.Fprintf(&b, `<item><title>%s</title><guid>%s</guid><pubDate>%s</pubDate>`+
			`<enclosure url="%%[1]s/audio/%s.mp3" type="audio/mpeg"/></item>`,
			name, guid, fmt.Sprintf("Fri, %02d Oct 2026 07:00:00 GMT", 20-i), guid)
	}

	b.WriteString(`</channel></rss>`)

	return b.String()
}
