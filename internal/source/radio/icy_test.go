// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// metaBlock builds one ICY metadata block: a length byte, then text padded to 16-byte units.
//
// Parameters:
//   - text: the metadata, such as StreamTitle='x';.
//
// Returns:
//   - []byte: the block.
func metaBlock(text string) []byte {
	units := (len(text) + 15) / 16
	block := make([]byte, 1+units*16)
	block[0] = byte(units)
	copy(block[1:], text)

	return block
}

// icyStream interleaves audio chunks of metaint bytes with metadata blocks.
//
// Parameters:
//   - audio: the audio bytes.
//   - metaint: the audio bytes between blocks.
//   - metas: the metadata text after each chunk, "" for an empty block.
//
// Returns:
//   - []byte: the stream as a station sends it.
func icyStream(audio []byte, metaint int, metas []string) []byte {
	var out bytes.Buffer

	for i := 0; len(audio) > 0; i++ {
		n := min(metaint, len(audio))
		out.Write(audio[:n])
		audio = audio[n:]

		if n < metaint {
			break
		}

		meta := ""
		if i < len(metas) {
			meta = metas[i]
		}

		if meta == "" {
			out.WriteByte(0)
		} else {
			out.Write(metaBlock(meta))
		}
	}

	return out.Bytes()
}

// TestICYReaderStripsMetadata covers the reader returning exactly the audio, with metadata
// blocks of every size removed. The reader also passes the checks of a correct reader.
func TestICYReaderStripsMetadata(t *testing.T) {
	t.Parallel()

	audio := bytes.Repeat([]byte("0123456789abcdef"), 400)
	stream := icyStream(audio, 1000, []string{"StreamTitle='One';", "", "StreamTitle='" + strings.Repeat("x", 200) + "';"})

	reader := newICYReader(bytes.NewReader(stream), 1000, func(string) {})
	require.NoError(t, iotest.TestReader(reader, audio))
}

// TestICYReaderTitles covers each new title being reported once, with repeats and empty blocks
// ignored. It also covers titles that hold apostrophes or extra fields.
func TestICYReaderTitles(t *testing.T) {
	t.Parallel()

	audio := bytes.Repeat([]byte{7}, 50)
	stream := icyStream(audio, 10, []string{
		"StreamTitle='Massive Attack - Teardrop';",
		"StreamTitle='Massive Attack - Teardrop';",
		"",
		"StreamTitle='Sinéad O'Connor - Troy';StreamUrl='https://x.example/';",
		"StreamUrl='https://x.example/';",
	})

	var titles []string

	reader := newICYReader(bytes.NewReader(stream), 10, func(title string) { titles = append(titles, title) })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, audio, got)
	assert.Equal(t, []string{"Massive Attack - Teardrop", "Sinéad O'Connor - Troy"}, titles)
}

// TestICYReaderPassThrough covers a station without metadata passing its audio through as is.
func TestICYReaderPassThrough(t *testing.T) {
	t.Parallel()

	audio := []byte("plain audio")
	reader := newICYReader(bytes.NewReader(audio), 0, func(string) { t.Error("no titles expected") })
	require.NoError(t, iotest.TestReader(reader, audio))
}

// TestICYReaderTruncated covers a stream that ends inside a metadata block, which is an
// unexpected end rather than a clean one.
func TestICYReaderTruncated(t *testing.T) {
	t.Parallel()

	stream := append(bytes.Repeat([]byte{1}, 10), 3, 'S', 't')

	_, err := io.ReadAll(newICYReader(bytes.NewReader(stream), 10, func(string) {}))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

// TestStreamTitle covers pulling the title out of metadata text, with escapes dropped and
// Latin-1 read as such.
func TestStreamTitle(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"StreamTitle='A - B';":                  "A - B",
		"StreamTitle='It's';StreamUrl='x';":     "It's",
		"StreamUrl='x';StreamTitle='Late';":     "Late",
		"StreamTitle='Unterminated":             "Unterminated",
		"StreamTitle='  Padded  ';\x00\x00\x00": "Padded",
		"StreamTitle='\x1b]52;c;aGk=\a';":       "]52;c;aGk=",
		"StreamTitle='Bj\xf6rk - J\xf3ga';":     "Björk - Jóga",
		"StreamUrl='x';":                        "",
		"":                                      "",
	}

	for meta, want := range tests {
		assert.Equal(t, want, streamTitle(meta), meta)
	}
}
