// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// fakeHLS answers HLS requests from memory, without a network, so tests whose playlists change over
// time run inside a synctest bubble, and counts the requests for each path.
type fakeHLS struct {
	// pages maps a path to what it serves.
	pages map[string]page
	// hits counts the requests for each path.
	hits map[string]int
	// at lists when each request for a path came.
	at map[string][]time.Time
	// mu guards hits and at.
	mu sync.Mutex
}

// page answers the request numbered hit, from 0, for one path.
type page func(hit int, req *http.Request) (int, []byte)

// fakeBase is the address the fake answers for.
const fakeBase = "http://hls.example"

// newFake returns a fake that serves pages.
//
// Parameters:
//   - pages: what each path serves.
//
// Returns:
//   - *fakeHLS: the fake.
func newFake(pages map[string]page) *fakeHLS {
	return &fakeHLS{pages: pages, hits: map[string]int{}, at: map[string][]time.Time{}, mu: sync.Mutex{}}
}

// RoundTrip answers a request from the pages.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the end of the request's context.
func (f *fakeHLS) RoundTrip(req *http.Request) (*http.Response, error) {
	err := req.Context().Err()
	if err != nil {
		return nil, fmt.Errorf("fake: %w", err)
	}

	f.mu.Lock()
	hit := f.hits[req.URL.Path]
	f.hits[req.URL.Path]++
	f.at[req.URL.Path] = append(f.at[req.URL.Path], time.Now())
	f.mu.Unlock()

	serve, ok := f.pages[req.URL.Path]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
	}

	status, body := serve(hit, req)

	header := http.Header{}
	if strings.HasSuffix(req.URL.Path, ".m3u8") {
		header.Set("Content-Type", "application/vnd.apple.mpegurl")
	}

	return &http.Response{
		StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(body)), Request: req,
		ContentLength: int64(len(body)),
	}, nil
}

// client returns an HTTP client whose requests the fake answers.
//
// Returns:
//   - *http.Client: the client.
func (f *fakeHLS) client() *http.Client {
	return &http.Client{Transport: f}
}

// requests returns how many requests came for a path.
//
// Parameters:
//   - path: the address's path.
//
// Returns:
//   - int: the count.
func (f *fakeHLS) requests(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.hits[path]
}

// times returns when the requests for a path came.
//
// Parameters:
//   - path: the address's path.
//
// Returns:
//   - []time.Time: the times, in order.
func (f *fakeHLS) times(path string) []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]time.Time(nil), f.at[path]...)
}

// fixed is a page that always serves body with a 200 status.
//
// Parameters:
//   - body: the bytes.
//
// Returns:
//   - page: the page.
func fixed(body []byte) page {
	return func(int, *http.Request) (int, []byte) { return http.StatusOK, body }
}

// text is a page that always serves a playlist's text.
//
// Parameters:
//   - body: the text.
//
// Returns:
//   - page: the page.
func text(body string) page {
	return fixed([]byte(body))
}

// status is a page that always fails with code.
//
// Parameters:
//   - code: the HTTP status.
//
// Returns:
//   - page: the page.
func status(code int) page {
	return func(int, *http.Request) (int, []byte) { return code, nil }
}

// silentFrames returns n silent MPEG-1 layer III frames at 128 kbit/s and 44.1 kHz in mono.
//
// Parameters:
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func silentFrames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// adtsFrames returns n ADTS frame headers of AAC LC, each followed by a few zero bytes, which sniff
// as packed AAC.
//
// Parameters:
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func adtsFrames(n int) []byte {
	frame := []byte{0xff, 0xf1, 0x50, 0x80, 0x01, 0x7f, 0xfc, 0, 0, 0}

	return bytes.Repeat(frame, n)
}

// tsPackets returns n MPEG-TS packets of padding, which sniff as MPEG-TS.
//
// Parameters:
//   - n: how many packets to return.
//
// Returns:
//   - []byte: the packets.
func tsPackets(n int) []byte {
	packet := make([]byte, 188)
	packet[0] = 0x47

	return bytes.Repeat(packet, n)
}

// id3v24 returns an ID3v2.4 tag holding frames.
//
// Parameters:
//   - frames: the frames.
//
// Returns:
//   - []byte: the tag.
func id3v24(frames ...[]byte) []byte {
	return id3Tag(4, 0, frames...)
}

// id3Tag returns an ID3v2 tag of version with flags holding frames.
//
// Parameters:
//   - version: the minor version, such as 4 for ID3v2.4.
//   - flags: the tag's flags.
//   - frames: the frames.
//
// Returns:
//   - []byte: the tag.
func id3Tag(version, flags byte, frames ...[]byte) []byte {
	body := bytes.Join(frames, nil)
	size := len(body)

	tag := []byte{'I', 'D', '3', version, 0, flags}
	tag = append(tag, byte(size>>21&0x7f), byte(size>>14&0x7f), byte(size>>7&0x7f), byte(size&0x7f))

	return append(tag, body...)
}

// textFrame returns an ID3v2.4 text frame in UTF-8.
//
// Parameters:
//   - id: the frame's ID.
//   - value: the text.
//
// Returns:
//   - []byte: the frame.
func textFrame(id, value string) []byte {
	body := append([]byte{encodingUTF8}, value...)
	size := len(body)

	frame := []byte(id)
	frame = append(frame, byte(size>>21&0x7f), byte(size>>14&0x7f), byte(size>>7&0x7f), byte(size&0x7f), 0, 0)

	return append(frame, body...)
}

// textFrameV23 returns an ID3v2.3 text frame with an encoding byte and raw text bytes.
//
// Parameters:
//   - id: the frame's ID.
//   - encoding: the encoding byte.
//   - value: the text in that encoding.
//
// Returns:
//   - []byte: the frame.
func textFrameV23(id string, encoding byte, value []byte) []byte {
	body := append([]byte{encoding}, value...)

	frame := []byte(id)
	frame = binary.BigEndian.AppendUint32(frame, uint32(len(body)))
	frame = append(frame, 0, 0)

	return append(frame, body...)
}

// livePlaylist returns a live media playlist of a count of segments named "seg<N>.mp3", numbered
// from a first sequence number, each lasting a target duration in seconds.
//
// Parameters:
//   - first: the first sequence number.
//   - count: how many segments to list.
//   - target: the length of each segment in seconds.
//
// Returns:
//   - string: the playlist.
func livePlaylist(first, count, target int) string {
	var b strings.Builder

	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n", target, first)

	for n := first; n < first+count; n++ {
		fmt.Fprintf(&b, "#EXTINF:%d.0,\nseg%d.mp3\n", target, n)
	}

	return b.String()
}

// segmentPages returns pages for the segments "seg<N>.mp3" from a first number to a last one. Each
// is an ID3 tag titled Song N and then a count of silent frames.
//
// Parameters:
//   - pages: the pages to add to.
//   - first: the first segment's number.
//   - last: the last segment's number.
//   - frames: how many frames each segment holds.
//
// Returns:
//   - map[string]page: the same pages.
func segmentPages(pages map[string]page, first, last, frames int) map[string]page {
	for n := first; n <= last; n++ {
		pages[fmt.Sprintf("/seg%d.mp3", n)] = fixed(segmentBytes(n, frames))
	}

	return pages
}

// segmentBytes returns the bytes of segment n, which are an ID3 tag titled Song n and then frames
// silent frames.
//
// Parameters:
//   - n: the segment's number.
//   - frames: how many frames it holds.
//
// Returns:
//   - []byte: the bytes.
func segmentBytes(n, frames int) []byte {
	return append(id3v24(textFrame("TIT2", fmt.Sprintf("Song %d", n))), silentFrames(frames)...)
}

// titleLog records the titles a stream reports.
type titleLog struct {
	// titles are the titles in order.
	titles []string
	// mu guards titles.
	mu sync.Mutex
}

// add records a title.
//
// Parameters:
//   - title: the title.
func (l *titleLog) add(title string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.titles = append(l.titles, title)
}

// all returns the titles recorded.
//
// Returns:
//   - []string: a copy of the titles, in order.
func (l *titleLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]string(nil), l.titles...)
}
