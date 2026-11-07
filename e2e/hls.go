// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// HLSStation is a fake internet radio station that streams over HLS, as the BBC's stations do.
// Its address answers with a master playlist naming one audio variant, whose live playlist gains
// a two-second segment every two seconds and holds the latest four. Each segment is silent MP3
// audio after an ID3 tag that names what is on air.
type HLSStation struct {
	// start is when the station went on air, which numbers the segments.
	start time.Time
	// server is the HTTP server.
	server *httptest.Server
	// Title is what the segments' ID3 tags say is on air, as Artist - Title.
	Title string
	// drop is the drop to come, set by [HLSStation.DropOnce].
	drop hlsDrop
	// loads counts the loads of the live playlist.
	loads int
	// mu guards drop and loads.
	mu sync.Mutex
}

// hlsDrop is a station's failure and recovery: the first segment asked for once the drop is due
// fails, and the next few loads of the playlist are refused.
type hlsDrop struct {
	// due is when the drop comes.
	due time.Time
	// refuse is how many loads of the playlist are refused after the failed segment.
	refuse int
	// on reports whether a drop is set.
	on bool
	// failed reports whether the segment failed already.
	failed bool
}

// The fake station's stream.
const (
	// hlsSegment is how long a segment plays, its target duration.
	hlsSegment = 2 * time.Second
	// hlsWindow is how many segments the live playlist holds.
	hlsWindow = 4
	// hlsFrames is how many silent frames fill a segment: two seconds of 1,152-sample frames at
	// 44.1 kHz, rounded up.
	hlsFrames = 77
	// hlsBandwidth is the variant's bandwidth in bits per second.
	hlsBandwidth = 128000
	// playlistType is the media type of the playlists.
	playlistType = "application/vnd.apple.mpegurl"
)

// NewHLSStation starts a fake HLS station that says Boards of Canada - Roygbiv is on air. The
// caller closes it.
//
// Returns:
//   - *HLSStation: the running station.
func NewHLSStation() *HLSStation {
	station := &HLSStation{
		start: time.Now(), server: nil, Title: "Boards of Canada - Roygbiv",
		drop: hlsDrop{due: time.Time{}, refuse: 0, on: false, failed: false}, loads: 0, mu: sync.Mutex{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hls/master.m3u8", station.master)
	mux.HandleFunc("GET /hls/audio/live.m3u8", station.live)
	mux.HandleFunc("GET /hls/audio/{segment}", station.segment)

	station.server = httptest.NewServer(mux)

	return station
}

// Close hangs up on every listener and stops the station.
func (s *HLSStation) Close() {
	s.server.CloseClientConnections()
	s.server.Close()
}

// DropOnce makes the first segment asked for after after fail with 503 Service Unavailable, as a
// broken edge server's does. Then the station refuses the next refuse loads of the playlist and
// plays on.
//
// Parameters:
//   - after: how long from now the drop comes.
//   - refuse: how many loads of the playlist are refused after it.
func (s *HLSStation) DropOnce(after time.Duration, refuse int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.drop = hlsDrop{due: time.Now().Add(after), refuse: refuse, on: true, failed: false}
}

// Loads returns how many times the live playlist was loaded.
//
// Returns:
//   - int: the loads.
func (s *HLSStation) Loads() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.loads
}

// URL returns the station's address, its master playlist.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234/hls/master.m3u8.
func (s *HLSStation) URL() string {
	return s.server.URL + "/hls/master.m3u8"
}

// live serves the live playlist: the latest segments, or a refusal during a drop.
//
// Parameters:
//   - resp: the response.
//   - _: the request.
func (s *HLSStation) live(resp http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()

	s.loads++

	refused := s.drop.on && s.drop.failed && s.drop.refuse > 0
	if refused {
		s.drop.refuse--
	}

	s.mu.Unlock()

	if refused {
		resp.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	newest := int(time.Since(s.start)/hlsSegment) + hlsWindow - 1
	first := newest - hlsWindow + 1

	var playlist strings.Builder

	fmt.Fprintf(&playlist, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n",
		int(hlsSegment/time.Second), first)

	for n := first; n <= newest; n++ {
		fmt.Fprintf(&playlist, "#EXTINF:%.3f,\nseg%d.mp3\n", hlsSegment.Seconds(), n)
	}

	resp.Header().Set("Content-Type", playlistType)

	_, _ = io.WriteString(resp, playlist.String()) //nolint:errcheck // A listener that hung up needs nothing more.
}

// master serves the master playlist, which names the one MP3 variant.
//
// Parameters:
//   - w: the response.
//   - _: the request.
func (s *HLSStation) master(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", playlistType)

	_, _ = fmt.Fprintf(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=%d,CODECS=\"mp4a.40.34\"\naudio/live.m3u8\n",
		hlsBandwidth)
}

// segment serves one segment: an ID3 tag that names what is on air, then silent MP3 frames. When
// the drop is due, it serves a failure.
//
// Parameters:
//   - resp: the response.
//   - _: the request.
func (s *HLSStation) segment(resp http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()

	fail := s.drop.on && !s.drop.failed && time.Now().After(s.drop.due)
	if fail {
		s.drop.failed = true
	}

	s.mu.Unlock()

	if fail {
		resp.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	artist, title, _ := strings.Cut(s.Title, " - ")
	body := append(nowOnAir(artist, title), bytes.Repeat(fixture.SilentFrame(), hlsFrames)...)

	resp.Header().Set("Content-Type", fixture.MPEGType)

	_, _ = resp.Write(body) //nolint:errcheck // A listener that hung up needs nothing more.
}

// nowOnAir returns the ID3v2.3 tag a packed audio segment starts with, which names what is on
// air.
//
// Parameters:
//   - artist: the artist.
//   - title: the title.
//
// Returns:
//   - []byte: the tag, header included.
func nowOnAir(artist, title string) []byte {
	frames := append(
		fixture.ID3Frame("TPE1", fixture.UTF16Text(artist)),
		fixture.ID3Frame("TIT2", fixture.UTF16Text(title))...,
	)
	tag := append([]byte("ID3"), fixture.ID3Version, 0, 0)

	return append(append(tag, fixture.Syncsafe(len(frames))...), frames...)
}
