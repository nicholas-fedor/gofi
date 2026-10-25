// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// seekServer is a fake server's stream calls: raw files served with byte ranges, as Navidrome
// serves them, and transcodes started at a time offset, recorded for the test.
type seekServer struct {
	// extensions is the getOpenSubsonicExtensions body.
	extensions string
	// files holds each song's raw file and media type, by ID.
	files map[string]rawFile
	// ranges lists the Range header of each raw stream call.
	ranges []string
	// offsets lists the timeOffset of each transcode call.
	offsets []string
	// asked counts the getOpenSubsonicExtensions calls.
	asked int
	// mu guards ranges, offsets and asked.
	mu sync.Mutex
	// whole makes raw streams ignore the Range header.
	whole bool
}

// rawFile is a song's file on the fake server.
type rawFile struct {
	// contentType is its media type.
	contentType string
	// data is the file.
	data []byte
}

// serve answers the stream and getOpenSubsonicExtensions calls.
func (s *seekServer) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case r.URL.Path == "/rest/getOpenSubsonicExtensions":
		s.asked++

		writeJSON(w, s.extensions)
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

// wav8 returns an 8-bit mono WAV file at 1 kHz of frames frames.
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
func mp3Frames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0xc0})

	return bytes.Repeat(frame, n)
}

// newSeekServer starts a fake server with a WAV song and an Ogg one.
func newSeekServer(t *testing.T, extensions string) (*seekServer, *Source) {
	t.Helper()

	fake := &seekServer{
		extensions: extensions,
		files: map[string]rawFile{
			"wav": {contentType: "audio/wav", data: wav8(5000)},
			"ogg": {contentType: "audio/ogg", data: append([]byte("OggS"), make([]byte, 5000)...)},
		},
	}

	return fake, NewSource(newClient(t, fakeServer(t, fake.serve), testPassword))
}

// transcodeOffsets is a getOpenSubsonicExtensions body that lists transcodeOffset, as
// Navidrome's does.
const transcodeOffsets = `{"subsonic-response":{"status":"ok","openSubsonic":true,"openSubsonicExtensions":[
	{"name":"formPost","versions":[1]},{"name":"transcodeOffset","versions":[1]}]}}`

// TestSourceOpenAtRange covers a WAV song opening partway through by byte ranges of its raw
// stream: the start of the file, then the frame of the offset to the end of its data.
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

// TestSourceOpenAtTranscodes covers a song that byte ranges cannot open partway through: a
// server with the transcodeOffset extension transcodes it to MP3 from the whole second before
// the offset, and the server is asked about its extensions once.
func TestSourceOpenAtTranscodes(t *testing.T) {
	t.Parallel()

	fake, source := newSeekServer(t, transcodeOffsets)

	for range 2 {
		stream, err := source.OpenAt(t.Context(), "ogg", 3700*time.Millisecond)
		require.NoError(t, err)
		require.NoError(t, stream.Body.Close())

		assert.Equal(t, 3*time.Second, stream.Start)
		assert.Equal(t, media.CodecMP3, stream.Codec)
	}

	assert.Equal(t, []string{"mp3@320@3", "mp3@320@3"}, fake.offsets)
	assert.Equal(t, 1, fake.asked)
}

// TestSourceOpenAtRefuses covers songs that cannot open partway through: a server without the
// transcodeOffset extension, one that is not OpenSubsonic, and one that sends whole files in
// place of ranges, which is never asked for a transcode.
func TestSourceOpenAtRefuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// extensions is the getOpenSubsonicExtensions body.
		extensions string
		// id is the song.
		id string
		// whole makes the server ignore ranges.
		whole bool
	}{
		{
			name: "no extension", id: "ogg",
			extensions: `{"subsonic-response":{"status":"ok","openSubsonicExtensions":[{"name":"formPost"}]}}`,
		},
		{
			name: "not OpenSubsonic", id: "ogg",
			extensions: `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"unknown method"}}}`,
		},
		{name: "no ranges", id: "wav", extensions: transcodeOffsets, whole: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake, source := newSeekServer(t, tt.extensions)
			fake.whole = tt.whole

			_, err := source.OpenAt(t.Context(), tt.id, 2*time.Second)
			require.ErrorIs(t, err, decode.ErrNotSeekable)
			assert.Empty(t, fake.offsets)
		})
	}
}
