// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// TestOpenMaster covers a master playlist:
//   - the audio variant with the highest bandwidth plays.
//   - its segments arrive one after another without their ID3 tags.
//   - each tag's title is reported once.
//   - the stream reports the variant's codec and bitrate.
//   - the stream decodes natively as MP3 and ends with its playlist.
func TestOpenMaster(t *testing.T) {
	t.Parallel()

	pages := segmentPages(map[string]page{
		"/master.m3u8": text("#EXTM3U\n" +
			`#EXT-X-STREAM-INF:BANDWIDTH=64000,CODECS="mp4a.40.34"` + "\nlow/index.m3u8\n" +
			`#EXT-X-STREAM-INF:BANDWIDTH=128000,CODECS="mp4a.40.34"` + "\nindex.m3u8\n"),
		"/index.m3u8": text(vodPlaylist),
	}, 0, 2, 3)
	pages["/seg1.mp3"] = fixed(segmentBytes(0, 3))

	fake := newFake(pages)
	titles := &titleLog{}

	stream, err := openFake(t, fake, "/master.m3u8", titles)
	require.NoError(t, err)

	got, err := io.ReadAll(stream)
	require.NoError(t, err)

	assert.Equal(t, silentFrames(9), got)
	assert.Equal(t, []string{"Song 0", "Song 2"}, titles.all(), "a title that repeats is reported once")
	assert.Equal(t, "MP3", stream.Codec())
	assert.Equal(t, int64(128000), stream.Bandwidth())
	assert.Equal(t, audio.CodecMP3, stream.Encoding())
	assert.True(t, stream.Ended())
	assert.Zero(t, fake.requests("/low/index.m3u8"))
}

// TestOpenFormats covers the formats a stream's first segment tells:
//   - MPEG-TS and packed AAC are read through ffmpeg.
//   - MPEG-TS without CODECS has no codec label.
//   - ADTS is AAC.
func TestOpenFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// body is the first segment.
		body []byte
		// codec is the label expected.
		codec string
	}{
		{name: "ts", body: tsPackets(4), codec: ""},
		{name: "adts with a tag", body: append(id3v24(textFrame("TIT2", "News")), adtsFrames(4)...), codec: "AAC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := newFake(map[string]page{
				"/index.m3u8": text("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6,\nseg.bin\n#EXT-X-ENDLIST\n"),
				"/seg.bin":    fixed(tt.body),
			})

			stream, err := openFake(t, fake, "/index.m3u8", nil)
			require.NoError(t, err)

			assert.Equal(t, audio.CodecAAC, stream.Encoding())
			assert.Equal(t, tt.codec, stream.Codec())
		})
	}
}

// TestOpenRefuses covers streams gofi refuses to play, each with its own error:
//   - encrypted segments.
//   - fragmented MP4.
//   - a plain M3U list.
//   - a variant whose playlist is a master playlist.
//   - a playlist without segments.
//   - a segment in an unknown format.
//   - a server that refuses the playlist or the first segment.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	media := "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6,\nseg.bin\n#EXT-X-ENDLIST\n"

	tests := []struct {
		// name names the case.
		name string
		// pages are what the fake serves, the playlist at /index.m3u8.
		pages map[string]page
		// err is the error expected.
		err error
	}{
		{name: "encrypted", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXTINF:6,\na.ts\n"),
		}, err: playlist.ErrEncrypted},
		{name: "fmp4 segment", pages: map[string]page{
			"/index.m3u8": text(media), "/seg.bin": fixed([]byte("\x00\x00\x00\x18ftypiso6")),
		}, err: ErrFragmentedMP4},
		{name: "plain m3u", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXTINF:-1,Groove Salad\nhttp://radio.example/groove.mp3\n"),
		}, err: playlist.ErrNotHLS},
		{name: "nested master", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nindex.m3u8\n"),
		}, err: playlist.ErrBadPlaylist},
		{name: "no segments", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-ENDLIST\n"),
		}, err: playlist.ErrBadPlaylist},
		{name: "unknown segment", pages: map[string]page{
			"/index.m3u8": text(media), "/seg.bin": fixed([]byte("OggS\x00\x02\x00\x00")),
		}, err: ErrUnknownSegment},
		{name: "playlist refused", pages: map[string]page{"/index.m3u8": status(http.StatusForbidden)}, err: ErrRefused},
		{name: "segment refused", pages: map[string]page{"/index.m3u8": text(media)}, err: ErrRefused},
		{name: "empty master", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\n"),
		}, err: playlist.ErrNoAudio},
		{name: "variant refused", pages: map[string]page{
			"/index.m3u8": text("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nvariant.m3u8\n"),
		}, err: ErrRefused},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := openFake(t, newFake(tt.pages), "/index.m3u8", nil)
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestOpenBadAddress covers an address that does not parse.
func TestOpenBadAddress(t *testing.T) {
	t.Parallel()

	_, err := Open(t.Context(), http.DefaultClient, "http://[::1", Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.ErrorIs(t, err, playlist.ErrBadPlaylist)

	_, err = OpenResponse(t.Context(), http.DefaultClient, &http.Response{
		Body: io.NopCloser(bytes.NewReader([]byte(vodPlaylist))),
	}, Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.ErrorIs(t, err, playlist.ErrBadPlaylist, "a response without its request names no address")
}

// TestOpenResponseRedirect covers a station whose address redirects to its playlist on another
// path: the response the station sent is used as it is, and its segments resolve against the
// address the playlist came from.
func TestOpenResponseRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.Handle("GET /station", http.RedirectHandler("/hls/live/index.m3u8", http.StatusFound))
	mux.HandleFunc("GET /hls/live/index.m3u8", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = w.Write([]byte(vodPlaylist))
	})

	for n := range 3 {
		body := segmentBytes(n, 2)

		mux.HandleFunc("GET /hls/live/seg"+string(rune('0'+n))+".mp3", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(body)
		})
	}

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	//nolint:bodyclose,noctx // OpenResponse closes the body of the test's own server.
	resp, err := server.Client().Get(server.URL + "/station")
	require.NoError(t, err)

	stream, err := OpenResponse(t.Context(), server.Client(), resp, Options{Title: nil, UserAgent: "", Start: 0, Fragmented: false})
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Close() })

	got, err := io.ReadAll(stream)
	require.NoError(t, err)
	assert.Equal(t, silentFrames(6), got)
}
