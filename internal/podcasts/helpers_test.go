// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// feedServer is a fake podcast host. It serves one feed at /feed.xml with an entity tag and a
// Last-Modified time, answering a request that sends them back with 304 Not Modified, and
// counts the requests.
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

// rssFeed is an RSS feed with iTunes tags: two episodes with audio, newest first, and an item
// without audio.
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

// newFeedServer starts a fake podcast host serving body, whose %[1]s verbs become its own
// address. The test closes it.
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
func (f *feedServer) URL() string {
	return f.server.URL + "/feed.xml"
}

// counts returns how many requests came and how many of them were conditional.
func (f *feedServer) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.requests, f.conditional
}

// set replaces the feed and its entity tag.
func (f *feedServer) set(body, etag string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.body, f.etag = body, etag
}

// fail makes the feed answer with status.
func (f *feedServer) fail(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.status = status
}

// serve answers a request for the feed.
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

// rssWith returns an RSS feed titled title whose items are given as title=guid pairs, newest
// first, each with an MP3 enclosure.
//
// Parameters:
//   - title: the podcast's title.
//   - items: the episodes, as title=guid.
//
// Returns:
//   - string: the feed, whose %[1]s verbs become the host's address.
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
