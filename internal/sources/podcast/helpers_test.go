// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// host is a fake podcast host: a feed whose episodes it serves, with byte ranges for some.
type host struct {
	// server is the HTTP server.
	server *httptest.Server
	// audio is the MP3 episode's file.
	audio []byte
}

// Episode files.
const (
	// frameSize is the size of one silent MP3 frame at 128 kbit/s and 44.1 kHz.
	frameSize = 417
	// episodeFrames is how many frames the MP3 episode holds, about 26 seconds.
	episodeFrames = 1000
)

// hostFeed is the host's feed: an MP3 episode served with ranges, the same file served without
// them, an M4A episode, and an episode of an unknown format. %[1]s becomes the host's address.
const hostFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Song Exploder</title><itunes:author>Hrishikesh Hirway</itunes:author>
  <itunes:image href="%[1]s/cover.png"/>
  <item><title>Ranged</title><guid>e1</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>26</itunes:duration><enclosure url="%[1]s/ranged.mp3" type="audio/mpeg"/></item>
  <item><title>Whole</title><guid>e2</guid><pubDate>Thu, 08 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/whole.mp3?token=secret" type="audio/mpeg"/></item>
  <item><title>Apple</title><guid>e3</guid><pubDate>Wed, 07 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/apple.m4a" type="audio/x-m4a"/></item>
  <item><title>Mystery</title><guid>e4</guid><pubDate>Tue, 06 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/mystery" type="audio/x-unknown"/></item>
  <item><title>Gone</title><guid>e5</guid><pubDate>Mon, 05 Oct 2026 07:00:00 GMT</pubDate>
    <enclosure url="%[1]s/gone.mp3" type="audio/mpeg"/></item>
</channel></rss>`

// newHost starts a fake podcast host, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *host: the host.
func newHost(t *testing.T) *host {
	t.Helper()

	served := &host{server: nil, audio: silentFrames(episodeFrames)}
	modified := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, hostFeed, served.server.URL)
	})
	mux.HandleFunc("GET /ranged.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "ranged.mp3", modified, bytes.NewReader(served.audio))
	})
	mux.HandleFunc("GET /whole.mp3", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(served.audio)
	})
	mux.HandleFunc("GET /apple.m4a", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "apple.m4a", modified, bytes.NewReader([]byte("....ftypM4A not audio at all")))
	})
	mux.HandleFunc("GET /mystery", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("?"))
	})
	mux.HandleFunc("GET /cover.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n not really"))
	})

	served.server = httptest.NewServer(mux)
	t.Cleanup(served.server.Close)

	return served
}

// silentFrames returns n silent MPEG-1 layer III frames at 128 kbit/s and 44.1 kHz in mono.
func silentFrames(n int) []byte {
	frame := make([]byte, frameSize)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// subscribed opens a database in a temporary directory with the host's podcast added, and a
// source of it.
//
// Parameters:
//   - t: the test.
//   - served: the host.
//
// Returns:
//   - *Source: the source.
//   - *store.Store: the database, closed when the test ends.
//   - map[string]podcasts.Episode: the episodes by title.
func subscribed(t *testing.T, served *host) (*Source, *store.Store, map[string]podcasts.Episode) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	podcast, err := podcasts.NewLibrary(db, httpx.NewClient()).Add(t.Context(), served.server.URL+"/feed.xml")
	require.NoError(t, err)

	episodes, err := podcasts.Episodes(t.Context(), db, podcast.ID, 0)
	require.NoError(t, err)

	byTitle := map[string]podcasts.Episode{}
	for _, episode := range episodes {
		byTitle[episode.Title] = episode
	}

	return NewSource(db, httpx.NewClient()), db, byTitle
}
