// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// PodcastHost is a fake podcast host. Its feed lists two episodes, each a minute of silent MP3
// audio served with byte ranges, so an episode opens where it stopped. It counts the requests
// for part of an episode.
type PodcastHost struct {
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
	// episodeFrames is how many silent frames fill an episode: a minute of 1,152-sample frames
	// at 44.1 kHz.
	episodeFrames = 2297
	// podcastFeed is the feed, whose %[1]s verbs become the host's address.
	podcastFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Night Sounds</title><itunes:author>Gofi Radio</itunes:author>
  <item><title>Owls at Dusk</title><guid>ns-2</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:00</itunes:duration><enclosure url="%[1]s/episodes/2.mp3" type="audio/mpeg"/></item>
  <item><title>Rain on Tin</title><guid>ns-1</guid><pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:00</itunes:duration><enclosure url="%[1]s/episodes/1.mp3" type="audio/mpeg"/></item>
</channel></rss>`
)

// NewPodcastHost starts a fake podcast host whose podcast is Night Sounds, by Gofi Radio. The
// caller closes it.
//
// Returns:
//   - *PodcastHost: the running host.
func NewPodcastHost() *PodcastHost {
	host := &PodcastHost{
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

// AddPodcast subscribes the sandbox to host's podcast, with gofi podcast add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - host: the fake host.
//
// Returns:
//   - error: the command failure.
func AddPodcast(ctx context.Context, sb *Sandbox, host *PodcastHost) error {
	_, err := sb.Run(ctx, "", "podcast", "add", host.URL())

	return err
}

// Close stops the host.
func (h *PodcastHost) Close() {
	h.server.CloseClientConnections()
	h.server.Close()
}

// Ranges returns how many requests asked for part of an episode.
//
// Returns:
//   - int: the requests.
func (h *PodcastHost) Ranges() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.ranges
}

// URL returns the feed's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234/feed.xml.
func (h *PodcastHost) URL() string {
	return h.server.URL + "/feed.xml"
}
