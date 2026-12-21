// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// feedServer is a fake podcast host. It serves one feed at /feed.xml with an entity tag and a
// Last-Modified time, and answers a request that sends them back with 304 Not Modified.
type feedServer struct {
	// server is the HTTP server.
	server *httptest.Server
	// body is the feed, in which each %[1]s verb becomes the server's address.
	body string
}

// lastModified is the Last-Modified time the fake sends.
const lastModified = "Sat, 10 Oct 2026 08:00:00 GMT"

// etag is the entity tag the fake sends.
const etag = `"v1"`

// rssFeed is an RSS feed with iTunes tags. It has two episodes with audio, newest first, and an
// item without audio. Its %[1]s verbs become the address of the host that serves it.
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

// newFeedServer starts a fake podcast host that serves the body it is given until the test ends.
//
// Parameters:
//   - t: the test.
//   - body: the feed, in which each %[1]s verb becomes the host's address.
//
// Returns:
//   - *feedServer: the host.
func newFeedServer(t *testing.T, body string) *feedServer {
	t.Helper()

	feeds := &feedServer{server: nil, body: body}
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

// serve answers a request for the feed.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *feedServer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/feed.xml" {
		http.NotFound(w, r)

		return
	}

	if r.Header.Get("If-None-Match") == etag && r.Header.Get("If-Modified-Since") == lastModified {
		w.WriteHeader(http.StatusNotModified)

		return
	}

	w.Header().Set("ETag", etag)
	w.Header().Set("Last-Modified", lastModified)
	w.Header().Set("Content-Type", "application/rss+xml")
	_, _ = fmt.Fprintf(w, f.body, f.server.URL)
}
