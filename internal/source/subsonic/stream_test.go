// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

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

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// seekServer is a fake server's stream calls, which it records for the test. It serves raw files
// with byte ranges as Navidrome does, and transcodes started at a time offset.
type seekServer struct {
	// extensions is the getOpenSubsonicExtensions body.
	extensions string
	// files maps each song's ID to its raw file and media type.
	files map[string]rawFile
	// ranges lists the Range header of each raw stream call.
	ranges []string
	// offsets lists the timeOffset of each transcode call.
	offsets []string
	// asked counts the getOpenSubsonicExtensions calls.
	asked int
	// mu guards ranges, offsets, and asked.
	mu sync.Mutex
	// whole makes raw streams ignore the Range header.
	whole bool
}

// stalledTranscode answers every request in memory as a server that transcodes as it sends
// does. It sends status 200 whatever the request's Range header, then 4 KiB of audio, and then
// nothing more.
type stalledTranscode struct {
	// ranges lists the Range header of each request.
	ranges []string
	// offsets lists the timeOffset of each request.
	offsets []string
	// mu guards ranges and offsets.
	mu sync.Mutex
}

// rawFile is a song's file on the fake server.
type rawFile struct {
	// contentType is its media type.
	contentType string
	// data is the file.
	data []byte
}

// serve answers the stream and getOpenSubsonicExtensions calls.
//
// Parameters:
//   - w: receives the answer.
//   - r: the request.
func (s *seekServer) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case r.URL.Path == "/rest/getOpenSubsonicExtensions":
		s.asked++

		subsonictest.WriteJSON(w, s.extensions)
	case query.Get("format") == "raw":
		s.ranges = append(s.ranges, r.Header.Get("Range"))

		file := s.files[query.Get("id")]
		w.Header().Set("Content-Type", file.contentType)

		if s.whole {
			_, _ = w.Write(file.data)

			return
		}

		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.data))
	default:
		s.offsets = append(s.offsets, query.Get("format")+"@"+query.Get("maxBitRate")+"@"+query.Get("timeOffset"))

		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(mp3Frames(20))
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
	s.offsets = append(s.offsets, req.URL.Query().Get("timeOffset"))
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

// wav8 returns a mono WAV file of 8-bit samples at 1 kHz.
//
// Parameters:
//   - frames: how many frames the file holds.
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

// mp3Frames returns n silent MPEG-1 layer III frames.
//
// Parameters:
//   - n: how many frames to return.
//
// Returns:
//   - []byte: the frames.
func mp3Frames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// newSeekServer starts a fake server with a WAV song and an Ogg one.
//
// Parameters:
//   - t: the test.
//   - extensions: the answer that lists the server's extensions.
//
// Returns:
//   - *seekServer: the fake server.
//   - *player: the player that streams from it.
func newSeekServer(t *testing.T, extensions string) (*seekServer, *player) {
	t.Helper()

	fake := &seekServer{
		extensions: extensions,
		files: map[string]rawFile{
			"wav": {contentType: "audio/wav", data: wav8(5000)},
			"ogg": {contentType: "audio/ogg", data: append([]byte("OggS"), make([]byte, 5000)...)},
		},
	}

	return fake, sourceOf(t, subsonictest.NewServer(t, fake.serve))
}

// transcodeOffsets is a getOpenSubsonicExtensions body that lists transcodeOffset.
const transcodeOffsets = `{"subsonic-response":{"status":"ok","openSubsonic":true,"openSubsonicExtensions":[
	{"name":"formPost","versions":[1]},{"name":"transcodeOffset","versions":[1]}]}}`

// TestSourceOpenAtRange covers a WAV song opening partway through by byte ranges of its raw stream.
// It reads the start of the file and then from the frame of the offset to the end of its data.
func TestSourceOpenAtRange(t *testing.T) {
	t.Parallel()

	fake, source := newSeekServer(t, transcodeOffsets)

	stream, err := source.OpenAt(t.Context(), "wav", 1500*time.Millisecond)
	require.NoError(t, err)

	t.Cleanup(func() { _ = stream.Body.Close() })

	assert.Equal(t, 1500*time.Millisecond, stream.Start)
	assert.Equal(t, 5*time.Second, stream.Length)
	assert.Equal(t, []string{"bytes=0-65535", "bytes=1544-5043"}, fake.ranges)
	assert.Empty(t, fake.offsets)
}

// TestSourceOpenAtTranscodes covers a song that byte ranges cannot open partway through. A
// server with the transcodeOffset extension transcodes it to MP3 from the whole second before
// the offset. The server is asked about its extensions once.
func TestSourceOpenAtTranscodes(t *testing.T) {
	t.Parallel()

	fake, source := newSeekServer(t, transcodeOffsets)

	for range 2 {
		stream, err := source.OpenAt(t.Context(), "ogg", 3700*time.Millisecond)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())

		assert.Equal(t, 3*time.Second, stream.Start)
		assert.Equal(t, audio.CodecMP3, stream.Codec)
	}

	assert.Equal(t, []string{"mp3@320@3", "mp3@320@3"}, fake.offsets)
	assert.Equal(t, 1, fake.asked)
}

// TestSourceOpenAtRefuses covers songs that cannot open partway through. They come from a server
// without the transcodeOffset extension or one that is not OpenSubsonic. They also come from one
// that sends whole files in place of ranges, which is never asked for a transcode.
func TestSourceOpenAtRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// extensions is the getOpenSubsonicExtensions body.
		extensions string
		// id is the song.
		id string
		// want is the failure's text.
		want string
		// whole makes the server ignore ranges.
		whole bool
	}{
		{
			name: "no extension", id: "ogg", want: `track is not seekable: the server cannot start this song partway through`,
			extensions: `{"subsonic-response":{"status":"ok","openSubsonicExtensions":[{"name":"formPost"}]}}`,
		},
		{
			name: "not OpenSubsonic", id: "ogg", want: `track is not seekable: the server cannot start this song partway through`,
			extensions: `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"unknown method"}}}`,
		},
		{name: "no ranges", id: "wav", extensions: transcodeOffsets, whole: true, want: `track is not seekable: fetch header: the server does not send byte ranges: HTTP 200`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake, source := newSeekServer(t, tt.extensions)
			fake.whole = tt.whole

			_, err := source.OpenAt(t.Context(), tt.id, 2*time.Second)
			require.ErrorIs(t, err, audio.ErrNotSeekable)
			require.EqualError(t, err, tt.want)
			assert.Empty(t, fake.offsets)
		})
	}
}

// TestSourceTranscodeAtStalls covers a server that stops sending partway through a transcode
// started at an offset.
//
// After 20 seconds with nothing the stream requests the rest from the byte where it stopped. A
// server that transcodes as it sends returns the whole stream. The read then fails instead of
// waiting for as long as the track plays.
func TestSourceTranscodeAtStalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		auth, err := api.TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
		require.NoError(t, err)

		server := &stalledTranscode{}

		client, err := api.New("http://navidrome.test/", auth, &http.Client{Transport: server})
		require.NoError(t, err)

		source := newPlayer(client, newExtensions(client))
		source.extensions.known, source.extensions.names = true, []string{transcodeOffset}

		stream, err := source.transcodeAt(t.Context(), "ogg", 3700*time.Millisecond)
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
		assert.Equal(t, []string{"3", "3"}, server.offsets)
	})
}
