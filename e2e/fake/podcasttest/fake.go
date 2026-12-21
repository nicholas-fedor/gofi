// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasttest

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// Host is a fake podcast host. Its feed lists two episodes, each a minute of silent MP3 audio. It
// serves them with byte ranges, which lets an episode open where it stopped, and counts the
// requests for part of an episode.
type Host struct {
	// server is the HTTP server.
	server *httptest.Server
	// audio is each episode's file.
	audio []byte
	// ranges counts the requests for part of an episode.
	ranges int
	// mu guards ranges.
	mu sync.Mutex
}

// The fake host's episodes.
const (
	// episodeFrames is how many silent frames fill an episode, a minute of 1,152-sample frames at
	// 44.1 kHz.
	episodeFrames = 2297
	// podcastFeed is the feed, in which each %[1]s verb becomes the host's address.
	podcastFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Night Sounds</title><itunes:author>Gofi Radio</itunes:author>
  <item><title>Owls at Dusk</title><guid>ns-2</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:00</itunes:duration><enclosure url="%[1]s/episodes/2.mp3" type="audio/mpeg"/></item>
  <item><title>Rain on Tin</title><guid>ns-1</guid><pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:00</itunes:duration><enclosure url="%[1]s/episodes/1.mp3" type="audio/mpeg"/></item>
</channel></rss>`
)

// New starts a fake podcast host whose podcast is "Night Sounds", by "Gofi Radio". The caller
// closes it.
//
// Returns:
//   - *Host: the running host.
func New() *Host {
	host := &Host{
		server: nil, audio: bytes.Repeat(fixture.SilentFrame(), episodeFrames), ranges: 0, mu: sync.Mutex{},
	}
	modified := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")

		_, _ = fmt.Fprintf(w, podcastFeed, host.server.URL)
	})
	mux.HandleFunc("GET /episodes/{file}", func(resp http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Range") != "" {
			host.mu.Lock()

			host.ranges++
			host.mu.Unlock()
		}

		resp.Header().Set("Content-Type", fixture.MPEGType)
		http.ServeContent(resp, req, req.PathValue("file"), modified, bytes.NewReader(host.audio))
	})

	host.server = httptest.NewServer(mux)

	return host
}

// Close stops the host.
func (h *Host) Close() {
	h.server.CloseClientConnections()
	h.server.Close()
}

// Ranges returns how many requests asked for part of an episode.
//
// Returns:
//   - int: the requests.
func (h *Host) Ranges() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.ranges
}

// URL returns the feed's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234/feed.xml.
func (h *Host) URL() string {
	return h.server.URL + "/feed.xml"
}
