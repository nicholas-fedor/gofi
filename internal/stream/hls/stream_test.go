// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// vodPlaylist is a playlist that ends, of three segments named seg0.mp3 to seg2.mp3.
const vodPlaylist = "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-PLAYLIST-TYPE:VOD\n" +
	"#EXTINF:6,\nseg0.mp3\n#EXTINF:6,\nseg1.mp3\n#EXTINF:6,\nseg2.mp3\n#EXT-X-ENDLIST\n"

// openFake opens the stream at path of a fake.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - path: the playlist's path.
//   - titles: receives the titles, or nil.
//
// Returns:
//   - *Stream: the stream, closed when the test ends.
//   - error: the open failure.
func openFake(t *testing.T, fake *fakeHLS, path string, titles *titleLog) (*Stream, error) {
	t.Helper()

	opts := Options{Title: nil, UserAgent: "gofi", Start: 0, Fragmented: false}
	if titles != nil {
		opts.Title = titles.add
	}

	stream, err := Open(t.Context(), fake.client(), fakeBase+path, opts)
	if err != nil {
		return nil, err
	}

	t.Cleanup(func() { _ = stream.Close() })

	return stream, nil
}

// TestStreamReader covers the stream as an io.Reader, as testing/iotest checks one. Reads of every
// size give the segments' audio, and the end is a bare io.EOF.
func TestStreamReader(t *testing.T) {
	t.Parallel()

	fake := newFake(segmentPages(map[string]page{"/index.m3u8": text(vodPlaylist)}, 0, 2, 2))

	stream, err := openFake(t, fake, "/index.m3u8", nil)
	require.NoError(t, err)

	require.NoError(t, iotest.TestReader(stream, silentFrames(6)))
}

// TestStreamGapsAndRanges covers segments that are sub-ranges of one resource, read by range
// requests, and a segment the playlist marks missing, which is skipped.
func TestStreamGapsAndRanges(t *testing.T) {
	t.Parallel()

	whole := append(silentFrames(2), silentFrames(3)...)
	size := len(silentFrames(2))

	fake := newFake(map[string]page{
		"/index.m3u8": text("#EXTM3U\n#EXT-X-TARGETDURATION:6\n" +
			"#EXTINF:6,\n#EXT-X-BYTERANGE:" + strconv.Itoa(size) + "@0\nall.mp3\n" +
			"#EXT-X-GAP\n#EXTINF:6,\nmissing.mp3\n" +
			"#EXTINF:6,\n#EXT-X-BYTERANGE:" + strconv.Itoa(len(whole)-size) + "\nall.mp3\n#EXT-X-ENDLIST\n"),
		"/all.mp3": func(_ int, req *http.Request) (int, []byte) {
			var first, last int

			_, _ = fmt.Sscanf(req.Header.Get("Range"), "bytes=%d-%d", &first, &last)

			return http.StatusPartialContent, whole[first : last+1]
		},
	})

	client := &http.Client{Transport: rangeHeaders{next: fake}}

	stream, err := Open(t.Context(), client, fakeBase+"/index.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Close() })

	got, err := io.ReadAll(stream)
	require.NoError(t, err)
	assert.Equal(t, whole, got)
	assert.Zero(t, fake.requests("/missing.mp3"))
}

// TestStreamBreaks covers a segment whose connection breaks partway, which fails the read with the
// break so the stream's owner can open it again.
func TestStreamBreaks(t *testing.T) {
	t.Parallel()

	fake := newFake(segmentPages(map[string]page{"/index.m3u8": text(vodPlaylist)}, 0, 2, 2))
	client := &http.Client{Transport: breaking{next: fake, path: "/seg1.mp3"}}

	stream, err := Open(t.Context(), client, fakeBase+"/index.m3u8", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Close() })

	_, err = io.ReadAll(stream)
	require.ErrorIs(t, err, errBroken)
	assert.False(t, stream.Ended())
}

// breaking answers the requests of next, breaking the body of path after its first bytes.
type breaking struct {
	// next answers the requests.
	next http.RoundTripper
	// path is the path whose body breaks.
	path string
}

// RoundTrip answers a request, with a body that breaks for path.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the request's failure.
func (b breaking) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := b.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	if req.URL.Path != b.path {
		return resp, nil
	}

	resp.Body = io.NopCloser(io.MultiReader(io.LimitReader(resp.Body, 100), iotest.ErrReader(errBroken)))

	return resp, nil
}
