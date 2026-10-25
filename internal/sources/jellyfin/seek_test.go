// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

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
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// seekServer is a fake server's audio endpoints: static streams served with byte ranges, and
// universal transcodes, recorded for the test.
type seekServer struct {
	// files holds each item's file and media type, by ID.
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

// rawFile is an item's file on the fake server.
type rawFile struct {
	// contentType is its media type.
	contentType string
	// data is the file.
	data []byte
}

// serve answers the static stream and universal calls.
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

// newSeekSource starts a fake server with a WAV item and an Ogg one.
func newSeekSource(t *testing.T) (*seekServer, *Source) {
	t.Helper()

	fake := &seekServer{files: map[string]rawFile{
		"wav": {contentType: "audio/wav", data: wav8(5000)},
		"ogg": {contentType: "audio/ogg", data: append([]byte("OggS"), make([]byte, 5000)...)},
	}}

	client, err := New(fakeServer(t, fake.serve).URL, testDevice, secrets.New(testToken), httpx.NewClient())
	require.NoError(t, err)

	return fake, NewSource(client, testUserID)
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

// TestSourceOpenAtTranscodes covers an item byte ranges cannot open partway through: it is
// transcoded to MP3 from the offset, in ticks, through the universal endpoint, which asks for
// MP3 alone so the server transcodes rather than sending the file from its start.
func TestSourceOpenAtTranscodes(t *testing.T) {
	t.Parallel()

	fake, source := newSeekSource(t)

	stream, err := source.OpenAt(t.Context(), "ogg", 3700*time.Millisecond)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	assert.Equal(t, 3700*time.Millisecond, stream.Start)
	assert.Equal(t, media.CodecMP3, stream.Codec)
	require.Len(t, fake.universal, 1)

	query := fake.universal[0]
	assert.Equal(t, []string{"37000000"}, query["StartTimeTicks"])
	assert.Equal(t, []string{"mp3"}, query["Container"])
	assert.Equal(t, []string{testUserID}, query["UserId"])
}

// TestSourceOpenAtNoRanges covers a server that sends the whole file in place of a range: the
// item cannot open partway through, and nothing is transcoded.
func TestSourceOpenAtNoRanges(t *testing.T) {
	t.Parallel()

	fake, source := newSeekSource(t)
	fake.whole = true

	_, err := source.OpenAt(t.Context(), "wav", 2*time.Second)
	require.ErrorIs(t, err, decode.ErrNotSeekable)
	assert.Empty(t, fake.universal)
}
