// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// stalledBody is a response body that blocks until it is closed.
type stalledBody struct {
	// closed is closed by Close.
	closed chan struct{}
}

// Read waits until the body is closed.
//
// Returns:
//   - int: always 0.
//   - error: always [io.ErrUnexpectedEOF].
func (b *stalledBody) Read([]byte) (int, error) {
	<-b.closed

	return 0, io.ErrUnexpectedEOF
}

// Close ends the wait.
//
// Returns:
//   - error: always nil.
func (b *stalledBody) Close() error {
	select {
	case <-b.closed:
	default:
		close(b.closed)
	}

	return nil
}

// TestIsPlaylistType covers the media types servers send HLS playlists with.
func TestIsPlaylistType(t *testing.T) {
	t.Parallel()

	for _, contentType := range []string{
		"application/vnd.apple.mpegurl", "application/x-mpegURL", "audio/mpegurl", "audio/x-mpegurl; charset=utf-8",
	} {
		assert.True(t, IsPlaylistType(contentType), contentType)
	}

	for _, contentType := range []string{"audio/mpeg", "audio/aac", "text/plain", "", ";;"} {
		assert.False(t, IsPlaylistType(contentType), contentType)
	}
}

// TestGetRange covers asking for a segment's sub-range:
//   - the Range header goes out.
//   - a 206 that starts at the offset is taken.
//   - a server that sends the whole resource instead is refused.
//   - an error status is refused.
func TestGetRange(t *testing.T) {
	t.Parallel()

	whole := []byte("0123456789")
	fake := newFake(map[string]page{
		"/ranged": func(_ int, req *http.Request) (int, []byte) {
			if req.Header.Get("Range") != "bytes=2-5" {
				return http.StatusBadRequest, nil
			}

			return http.StatusPartialContent, whole[2:6]
		},
		"/whole": fixed(whole),
		"/gone":  status(http.StatusGone),
	})
	part := playlist.Segment{URI: nil, Title: "", Duration: 0, Sequence: 0, Offset: 2, Length: 4, Gap: false}

	ranged := &http.Client{Transport: rangeHeaders{next: fake}}

	resp, err := get(t.Context(), ranged, mustURL(t, fakeBase+"/ranged"), "gofi", part)
	require.NoError(t, err)

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, "2345", string(got))

	_, err = get(t.Context(), fake.client(), mustURL(t, fakeBase+"/whole"), "", part) //nolint:bodyclose // get closes it.
	require.ErrorIs(t, err, httpx.ErrNoRanges)

	_, err = get(t.Context(), fake.client(), mustURL(t, fakeBase+"/gone"), "", playlist.NewSegment()) //nolint:bodyclose // get closes it.
	require.ErrorIs(t, err, errRefused)
	assert.Contains(t, err.Error(), "HTTP 410")
}

// TestGetRedacts covers a request failure, whose address loses its query string, where a token may
// ride.
func TestGetRedacts(t *testing.T) {
	t.Parallel()

	client := &http.Client{Transport: failing{}}
	target := mustURL(t, "http://hls.example/a.m3u8?token=secret")

	_, err := get(t.Context(), client, target, "", playlist.NewSegment()) //nolint:bodyclose // get fails.
	require.ErrorIs(t, err, errBroken)
	assert.NotContains(t, err.Error(), "secret")
}

// TestReadPlaylist covers reading a playlist. The text comes whole, one over the limit is refused,
// and a server that stalls is cut off.
func TestReadPlaylist(t *testing.T) {
	t.Parallel()

	body, err := readPlaylist(&http.Response{Body: io.NopCloser(strings.NewReader("#EXTM3U\n"))}, time.Second)
	require.NoError(t, err)
	assert.Equal(t, "#EXTM3U\n", string(body))

	huge := io.NopCloser(bytes.NewReader(make([]byte, maxPlaylist+1)))

	_, err = readPlaylist(&http.Response{Body: huge}, time.Second)
	require.ErrorIs(t, err, playlist.ErrBadPlaylist)

	_, err = readPlaylist(&http.Response{Body: &stalledBody{closed: make(chan struct{})}}, 10*time.Millisecond)
	require.Error(t, err)
}

// rangeHeaders answers the requests of next with a Content-Range header for each 206.
type rangeHeaders struct {
	// next answers the requests.
	next http.RoundTripper
}

// RoundTrip adds the Content-Range of a partial response.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the request's failure.
func (r rangeHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusPartialContent {
		return resp, nil
	}

	spec := strings.TrimPrefix(req.Header.Get("Range"), "bytes=")
	resp.Header.Set("Content-Range", "bytes "+spec+"/*")

	return resp, nil
}

// TestFragments covers fragmented MP4 segments.
//
// A stream opened for them sends the initialization section first. Then it sends the segments, from
// the one that contains its start. It refuses a stream not opened for them, a live playlist, a
// section the server refuses, and one too large.
func TestFragments(t *testing.T) {
	t.Parallel()

	const fmp4 = "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXT-X-MAP:URI=\"init.mp4\"\n" +
		"#EXTINF:4,\ndata0.m4s\n#EXTINF:4,\ndata1.m4s\n"

	ended := fmp4 + "#EXT-X-ENDLIST\n"
	pages := func(playlist string, init page) map[string]page {
		return map[string]page{
			"/index.m3u8": text(playlist), "/init.mp4": init,
			"/data0.m4s": fixed([]byte("moof0")), "/data1.m4s": fixed([]byte("moof1")),
		}
	}
	ranged := fixed([]byte("ftyp"))

	tests := []struct {
		// name names the case.
		name string
		// pages are what the fake serves.
		pages map[string]page
		// start is where the stream starts.
		start time.Duration
		// want is what the stream reads, when it opens.
		want string
		// err is the error expected from the open, or nil.
		err error
	}{
		{name: "whole", pages: pages(ended, ranged), start: 0, want: "ftypmoof0moof1", err: nil},
		{name: "partway", pages: pages(ended, ranged), start: 5 * time.Second, want: "ftypmoof1", err: nil},
		{name: "live", pages: pages(fmp4, ranged), start: 0, want: "", err: errFragmentedMP4},
		{name: "refused", pages: pages(ended, status(http.StatusForbidden)), start: 0, want: "", err: errRefused},
		{name: "too large", pages: pages(ended, func(int, *http.Request) (int, []byte) {
			return http.StatusOK, bytes.Repeat([]byte("x"), maxInit+1)
		}), start: 0, want: "", err: playlist.ErrBadPlaylist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := Options{Title: nil, UserAgent: "", Start: tt.start, Fragmented: true}

			stream, err := Open(t.Context(), newFake(tt.pages).client(), fakeBase+"/index.m3u8", opts)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)

				return
			}

			require.NoError(t, err)
			t.Cleanup(func() { _ = stream.Close() })

			got, err := io.ReadAll(stream)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
			assert.Equal(t, audio.CodecM4A, stream.Encoding())
			assert.Equal(t, 8*time.Second, stream.Length())
		})
	}

	_, err := Open(t.Context(), newFake(pages(ended, ranged)).client(), fakeBase+"/index.m3u8",
		Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.ErrorIs(t, err, errFragmentedMP4, "a stream that does not ask for fragmented MP4 refuses it")
}

// failing fails every request.
type failing struct{}

// RoundTrip fails, and the client wraps the failure in a URL error with the address.
//
// Returns:
//   - *http.Response: always nil.
//   - error: always the failure.
func (failing) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errBroken
}

// mustURL parses an address.
//
// Parameters:
//   - t: the test.
//   - raw: the address.
//
// Returns:
//   - *url.URL: the parsed address.
func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(raw)
	require.NoError(t, err)

	return parsed
}
