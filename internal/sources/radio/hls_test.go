// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/stream/hls"
)

// hlsStation is a fake HLS station. Its playlist at /live gains a segment on each load, and the
// segments, seg<N>.mp3, are silent MP3 frames after an ID3 tag titled Song N. A segment listed
// in failOnce fails its first request.
type hlsStation struct {
	// failOnce lists the segments whose first request fails.
	failOnce map[string]bool
	// playlist returns the playlist of the load numbered hit, from 0.
	playlist func(hit int) string
	// segment returns the bytes of segment n, or is nil for an ID3 tag titled Song n and silent
	// MP3 frames.
	segment func(n int) []byte
	// contentType is the playlist's media type.
	contentType string
	// loads counts the playlist's loads.
	loads int
	// mu guards failOnce and loads.
	mu sync.Mutex
}

// hlsFrames is how many silent frames each segment of the fake holds, about a second.
const hlsFrames = 38

// growingPlaylist returns a live playlist of three one-second segments from sequence hit.
func growingPlaylist(hit int) string {
	var b strings.Builder

	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:%d\n", hit)

	for n := hit; n < hit+3; n++ {
		fmt.Fprintf(&b, "#EXTINF:1.0,\nseg%d.mp3\n", n)
	}

	return b.String()
}

// serve answers the station's requests.
func (h *hlsStation) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()

	if r.URL.Path == "/live" || strings.HasSuffix(r.URL.Path, ".m3u8") {
		hit := h.loads
		h.loads++
		h.mu.Unlock()

		w.Header().Set("Content-Type", h.contentType)
		_, _ = w.Write([]byte(h.playlist(hit)))

		return
	}

	fail := h.failOnce[r.URL.Path]
	delete(h.failOnce, r.URL.Path)
	h.mu.Unlock()

	var n int

	_, err := fmt.Sscanf(strings.TrimSuffix(path.Base(r.URL.Path), path.Ext(r.URL.Path)), "seg%d", &n)
	if err != nil || fail {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	if h.segment != nil {
		_, _ = w.Write(h.segment(n))

		return
	}

	_, _ = w.Write(append(id3Title(fmt.Sprintf("Song %d", n)), silentFrames(hlsFrames)...))
}

// playlistLoads returns how many times the playlist was loaded.
func (h *hlsStation) playlistLoads() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.loads
}

// newHLSStation starts a fake HLS station.
func newHLSStation(t *testing.T, station *hlsStation) *httptest.Server {
	t.Helper()

	if station.contentType == "" {
		station.contentType = "application/vnd.apple.mpegurl"
	}

	server := httptest.NewServer(http.HandlerFunc(station.serve))
	t.Cleanup(server.Close)

	return server
}

// id3Title returns an ID3v2.4 tag whose title frame holds title in UTF-8.
func id3Title(title string) []byte {
	body := append([]byte{3}, title...)
	frame := append([]byte("TIT2"), 0, 0, 0, byte(len(body)), 0, 0)
	frame = append(frame, body...)

	return append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, byte(len(frame))}, frame...)
}

// TestOpenHLS covers a station whose address answers with an HLS master playlist: its variant
// plays as one stream named for the native MP3 decoder, without the segments' ID3 tags, the
// tags' titles reach the title box cleaned of control characters, and the report says the
// variant's codec and bitrate and that the station sends no ICY metadata.
func TestOpenHLS(t *testing.T) {
	t.Parallel()

	station := &hlsStation{failOnce: nil, playlist: func(int) string {
		return "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nseg0.mp3\n#EXTINF:1,\nseg1.mp3\n#EXT-X-ENDLIST\n"
	}, contentType: "application/vnd.apple.mpegurl"}

	master := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=128000,CODECS=\"mp4a.40.34\"\nindex.m3u8\n"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /master", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpegurl")
		_, _ = w.Write([]byte(master))
	})
	mux.Handle("GET /", http.HandlerFunc(station.serve))

	front := httptest.NewServer(mux)
	t.Cleanup(front.Close)

	titles, streams := NewTitles(), NewStreams()
	source := NewSource(httpx.NewClient(), titles)
	source.UseStreams(streams)

	stream, err := source.Open(t.Context(), front.URL+"/master")
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, media.CodecMP3, stream.Codec)
	assert.NotNil(t, stream.Redial)

	got, err := io.ReadAll(stream.Body)
	require.NoError(t, err)
	assert.Equal(t, silentFrames(2*hlsFrames), got)

	_, title, ok := titles.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, "Song 1", title)

	_, info, ok := streams.Next(t.Context())
	require.True(t, ok)
	assert.Equal(t, media.Live{
		Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128}, ICY: false,
	}, info)

	_, err = stream.Redial(t.Context())
	require.ErrorIs(t, err, ErrEnded, "a playlist that ended is not opened again")
}

// TestOpenHLSByPath covers a station that sends its playlist with a media type of no help: a
// path ending in .m3u8 is read as a playlist.
func TestOpenHLSByPath(t *testing.T) {
	t.Parallel()

	station := &hlsStation{failOnce: nil, playlist: growingPlaylist, contentType: "text/plain"}
	server := newHLSStation(t, station)

	stream, err := NewSource(httpx.NewClient(), nil).Open(t.Context(), server.URL+"/radio/live.m3u8")
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	got := make([]byte, len(silentFrames(hlsFrames)))

	_, err = io.ReadFull(stream.Body, got)
	require.NoError(t, err)
	assert.Equal(t, silentFrames(hlsFrames), got)
}

// TestOpenHLSRefuses covers the playlists a station is refused for: an M3U list of stream
// addresses, sent with a playlist media type, is no format gofi plays, and encrypted segments
// are refused by name.
func TestOpenHLSRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// playlist is what the station sends.
		playlist string
		// err is the error expected.
		err error
	}{
		{name: "plain m3u", playlist: "#EXTM3U\n#EXTINF:-1,Groove Salad\nhttp://radio.example/groove.mp3\n", err: ErrUnknownFormat},
		{
			name:     "encrypted",
			playlist: "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXTINF:6,\na.ts\n",
			err:      hls.ErrEncrypted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			station := &hlsStation{failOnce: nil, playlist: func(int) string { return tt.playlist }}
			server := newHLSStation(t, station)

			_, err := NewSource(httpx.NewClient(), nil).Open(t.Context(), server.URL+"/live")
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestHLSStationReconnects covers an HLS station whose segment fails: the stream plays on
// without ending, with silence while it reconnects, reports reconnecting until it does, and the
// new connection loads the playlist again and plays from its live edge.
func TestHLSStationReconnects(t *testing.T) {
	t.Parallel()

	station := &hlsStation{failOnce: map[string]bool{"/seg2.mp3": true}, playlist: growingPlaylist}
	server := newHLSStation(t, station)

	titles := NewTitles()
	source := NewSource(httpx.NewClient(), titles)
	source.backoff = backoff{first: 10 * time.Millisecond, limit: 20 * time.Millisecond, giveUp: 5 * time.Second, stall: time.Second, headers: time.Second}

	registry := sources.NewRegistry()
	registry.Register(sources.RadioKey, source)

	dec, err := open.New(registry, nil).Open(t.Context(), &playback.Item{Source: sources.RadioKey, Ref: server.URL + "/live"})
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	live, ok := dec.Stream.(*decode.Live)
	require.True(t, ok, "an HLS station plays through the live decode ring")

	out := make([][2]float64, 4096)
	reconnected := false

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		n, playing := live.Stream(out)
		require.True(t, playing, "the stream plays on through the failure")
		require.Equal(t, len(out), n)

		reconnected = reconnected || live.Reconnecting()

		if reconnected && station.playlistLoads() >= 2 && !live.Reconnecting() {
			break
		}

		require.True(t, time.Now().Before(deadline), "the station never came back")
	}

	assert.NoError(t, live.Err())
}

// TestHLSThroughFFmpeg covers HLS stations whose segments are AAC, in MPEG-TS and packed ADTS:
// the stream is named for ffmpeg, which decodes the tone from stdin into the live decode ring, and once
// the playlist, which ends, has played out, the stream ends with ErrEnded rather than redialing.
func TestHLSThroughFFmpeg(t *testing.T) {
	t.Parallel()

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	for _, fixture := range []string{"segment-aac.ts", "segment-aac.aac"} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			body, err := os.ReadFile(filepath.Join("testdata", fixture))
			require.NoError(t, err)

			station := &hlsStation{failOnce: nil, playlist: func(int) string {
				return "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nseg0" + path.Ext(fixture) +
					"\n#EXTINF:1,\nseg1" + path.Ext(fixture) + "\n#EXT-X-ENDLIST\n"
			}, segment: func(int) []byte { return body }}
			server := newHLSStation(t, station)

			registry := sources.NewRegistry()
			registry.UseFFmpeg(ff != nil)
			registry.Register(sources.RadioKey, NewSource(httpx.NewClient(), nil))

			dec, err := open.New(registry, ff).Open(t.Context(), &playback.Item{Source: sources.RadioKey, Ref: server.URL + "/live"})
			require.NoError(t, err)

			t.Cleanup(func() { _ = dec.Stream.Close() })

			live, ok := dec.Stream.(*decode.Live)
			require.True(t, ok)
			assert.Equal(t, output.DefaultSampleRate, int(dec.Format.SampleRate))

			out := make([][2]float64, 4096)
			heard := false

			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
				n, playing := live.Stream(out)
				heard = heard || slices.ContainsFunc(out[:n], func(frame [2]float64) bool { return frame[0] != 0 })

				if !playing {
					break
				}

				require.True(t, time.Now().Before(deadline), "the stream never ended")
			}

			assert.True(t, heard, "the tone decoded")
			require.ErrorIs(t, live.Err(), ErrEnded)
		})
	}
}
