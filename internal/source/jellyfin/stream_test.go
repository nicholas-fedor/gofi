// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// seekServer is a fake server's audio endpoints, which record their calls for the test. It serves
// static streams with byte ranges and universal transcodes.
type seekServer struct {
	// files maps each item's ID to its file and media type.
	files map[string]rawFile
	// ranges lists the Range header of each static stream call.
	ranges []string
	// universal lists the query of each universal call.
	universal []map[string][]string
	// mu guards ranges and universal.
	mu sync.Mutex
	// whole makes static streams ignore the Range header.
	whole bool
}

// stalledTranscode answers every request in memory as a server transcoding as it sends does. It
// sends status 200 whatever the Range header, 4 KiB of audio, and then nothing more.
type stalledTranscode struct {
	// ranges lists the Range header of each request.
	ranges []string
	// starts lists the StartTimeTicks of each request.
	starts []string
	// mu guards ranges and starts.
	mu sync.Mutex
}

// rawFile is an item's file on the fake server.
type rawFile struct {
	// contentType is its media type.
	contentType string
	// data is the file.
	data []byte
}

// serve answers the static stream and universal calls.
//
// Parameters:
//   - w: receives the answer.
//   - r: the request.
func (s *seekServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch r.URL.Path {
	case "/Audio/wav/stream", "/Audio/ogg/stream":
		if r.URL.Query().Get("static") != "true" {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		s.ranges = append(s.ranges, r.Header.Get("Range"))

		file := s.files["ogg"]
		if r.URL.Path == "/Audio/wav/stream" {
			file = s.files["wav"]
		}

		w.Header().Set("Content-Type", file.contentType)

		if s.whole {
			_, _ = w.Write(file.data)

			return
		}

		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.data))
	case "/Audio/ogg/universal":
		s.universal = append(s.universal, r.URL.Query())

		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(make([]byte, 100))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// RoundTrip records the request and returns a response whose body stops sending after 4 KiB.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: always nil.
func (s *stalledTranscode) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.ranges = append(s.ranges, req.Header.Get("Range"))
	s.starts = append(s.starts, req.URL.Query().Get("StartTimeTicks"))
	s.mu.Unlock()

	reader, writer := io.Pipe()

	go func() {
		_, _ = writer.Write(make([]byte, 4096))
	}()

	return &http.Response{
		Status: "200 OK", StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"audio/mpeg"}},
		Body: reader, Request: req, ContentLength: -1,
	}, nil
}

// wav8 returns a mono WAV file with 8-bit samples at 1 kHz, as long as the frame count passed in.
//
// Parameters:
//   - frames: the length in frames.
//
// Returns:
//   - []byte: the file.
func wav8(frames int) []byte {
	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(36+frames))
	out.WriteString("WAVEfmt ")

	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(1000), uint32(1000), uint16(1), uint16(8)} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}

	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(frames))
	out.Write(make([]byte, frames))

	return out.Bytes()
}

// newSeekSource starts a fake server with a WAV item and an Ogg one.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *seekServer: the fake server.
//   - *player: the player that streams from it.
func newSeekSource(t *testing.T) (*seekServer, *player) {
	t.Helper()

	fake := &seekServer{files: map[string]rawFile{
		"wav": {contentType: "audio/wav", data: wav8(5000)},
		"ogg": {contentType: "audio/ogg", data: append([]byte("OggS"), make([]byte, 5000)...)},
	}}

	return fake, sourceOf(t, jellyfintest.NewServer(t, fake.serve).URL, httpx.NewClient())
}

// TestSourceOpenAtRange covers a WAV item opening partway through by byte ranges of its static
// stream, with the token in the Authorization header only.
func TestSourceOpenAtRange(t *testing.T) {
	t.Parallel()

	fake, source := newSeekSource(t)

	stream, err := source.OpenAt(t.Context(), "wav", 1500*time.Millisecond)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, 1500*time.Millisecond, stream.Start)
	assert.Equal(t, []string{"bytes=0-65535", "bytes=1544-5043"}, fake.ranges)
	assert.Empty(t, fake.universal)
}

// TestSourceOpenAtTranscodes covers an item byte ranges cannot open partway through. It is
// transcoded to MP3 through the universal endpoint from the offset in ticks. The request accepts
// MP3 alone so the server transcodes rather than sending the file from its start.
func TestSourceOpenAtTranscodes(t *testing.T) {
	t.Parallel()

	fake, source := newSeekSource(t)

	stream, err := source.OpenAt(t.Context(), "ogg", 3700*time.Millisecond)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	assert.Equal(t, 3700*time.Millisecond, stream.Start)
	assert.Equal(t, audio.CodecMP3, stream.Codec)
	require.Len(t, fake.universal, 1)

	query := fake.universal[0]
	assert.Equal(t, []string{"37000000"}, query["StartTimeTicks"])
	assert.Equal(t, []string{"mp3"}, query["Container"])
	assert.Equal(t, []string{jellyfintest.CatalogUserID}, query["UserId"])
}

// TestSourceOpenAtNoRanges covers a server that sends the whole file in place of a range. The
// item cannot open partway through, and nothing is transcoded.
func TestSourceOpenAtNoRanges(t *testing.T) {
	t.Parallel()

	fake, source := newSeekSource(t)
	fake.whole = true

	_, err := source.OpenAt(t.Context(), "wav", 2*time.Second)
	require.ErrorIs(t, err, audio.ErrNotSeekable)
	require.EqualError(t, err, `track is not seekable: fetch header: the server does not send byte ranges: HTTP 200`)
	assert.Empty(t, fake.universal)
}

// TestSourceTranscodeAtStalls covers a server that stops sending partway through a transcode
// started at an offset.
//
// After 20 seconds with nothing the stream requests the rest from the first byte it has not read. A
// server transcoding as it sends returns the whole stream. The read then fails rather than waiting
// for as long as the track plays.
func TestSourceTranscodeAtStalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &stalledTranscode{}

		played := sourceOf(t, "http://jellyfin.test", &http.Client{Transport: server})

		stream, err := played.transcodeAt(t.Context(), "ogg", 3700*time.Millisecond)
		require.NoError(t, err)

		t.Cleanup(func() { _ = stream.Body.Close() })

		got, err := io.ReadAll(stream.Body)
		require.EqualError(t, err, "stream ended at byte 4096: the stream stopped sending\n"+
			"the server does not send byte ranges: HTTP 200")
		require.ErrorIs(t, err, httpx.ErrNoRanges)
		assert.Len(t, got, 4096)

		server.mu.Lock()
		defer server.mu.Unlock()

		assert.Equal(t, []string{"bytes=0-", "bytes=4096-"}, server.ranges)
		assert.Equal(t, []string{"37000000", "37000000"}, server.starts)
	})
}
