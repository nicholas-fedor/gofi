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

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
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

// icyStream interleaves sound chunks of metaint bytes with metadata blocks.
//
// Parameters:
//   - sound: the sound bytes.
//   - metaint: the sound bytes between blocks.
//   - metas: the metadata text after each chunk, "" for an empty block.
//
// Returns:
//   - []byte: the stream as a station sends it.
func icyStream(sound []byte, metaint int, metas []string) []byte {
	var out bytes.Buffer

	for i := 0; len(sound) > 0; i++ {
		n := min(metaint, len(sound))
		out.Write(sound[:n])
		sound = sound[n:]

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

// TestICYReaderStripsMetadata covers the reader returning exactly the sound, with metadata
// blocks of every size removed. The reader also passes the checks of a correct reader.
func TestICYReaderStripsMetadata(t *testing.T) {
	t.Parallel()

	sound := bytes.Repeat([]byte("0123456789abcdef"), 400)
	stream := icyStream(sound, 1000, []string{"StreamTitle='One';", "", "StreamTitle='" + strings.Repeat("x", 200) + "';"})

	reader := newICYReader(bytes.NewReader(stream), 1000, func(audio.OnAir) {})
	require.NoError(t, iotest.TestReader(reader, sound))
}

// TestICYReaderTitles covers each change of what is on air being reported once, with repeats,
// empty blocks and blocks without a title ignored. It also covers titles that hold apostrophes,
// and the art a block links to beside its title.
func TestICYReaderTitles(t *testing.T) {
	t.Parallel()

	sound := bytes.Repeat([]byte{7}, 60)
	stream := icyStream(sound, 10, []string{
		"StreamTitle='Massive Attack - Teardrop';",
		"StreamTitle='Massive Attack - Teardrop';",
		"",
		"StreamTitle='Sinéad O'Connor - Troy';StreamUrl='https://x.example/troy.jpg';",
		"StreamTitle='Sinéad O'Connor - Troy';StreamUrl='https://x.example/logo.jpg';",
		"StreamUrl='https://x.example/';",
	})

	var reported []audio.OnAir

	reader := newICYReader(bytes.NewReader(stream), 10, func(now audio.OnAir) { reported = append(reported, now) })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, sound, got)
	assert.Equal(t, []audio.OnAir{
		{Title: "Massive Attack - Teardrop", Art: ""},
		{Title: "Sinéad O'Connor - Troy", Art: "https://x.example/troy.jpg"},
		{Title: "Sinéad O'Connor - Troy", Art: "https://x.example/logo.jpg"},
	}, reported)
}

// TestICYReaderPassThrough covers a station without metadata passing its sound through as is.
func TestICYReaderPassThrough(t *testing.T) {
	t.Parallel()

	sound := []byte("plain audio")
	reader := newICYReader(bytes.NewReader(sound), 0, func(audio.OnAir) { t.Error("no titles expected") })
	require.NoError(t, iotest.TestReader(reader, sound))
}

// TestICYReaderTruncated covers a stream that ends inside a metadata block, which is an
// unexpected end rather than a clean one.
func TestICYReaderTruncated(t *testing.T) {
	t.Parallel()

	stream := append(bytes.Repeat([]byte{1}, 10), 3, 'S', 't')

	_, err := io.ReadAll(newICYReader(bytes.NewReader(stream), 10, func(audio.OnAir) {}))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

// TestMetaField covers pulling a field out of metadata text, as the title cleans it, with escape
// characters dropped and Latin-1 text decoded.
func TestMetaField(t *testing.T) {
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
		assert.Equal(t, want, format.CleanText(metaField(meta, titleKey), maxText), meta)
	}

	assert.Equal(t, "https://x.example/a.jpg", metaField("StreamTitle='A';StreamUrl='https://x.example/a.jpg';", artKey))
}

// TestArtLink covers the art links kept, which are absolute http and https links to a host. It
// also covers other values a station might send in StreamUrl, which are dropped.
func TestArtLink(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://somafm.com/logos/512/defcon512.jpg": "https://somafm.com/logos/512/defcon512.jpg",
		" http://x.example/a.png ":                   "http://x.example/a.png",
		"":                                           "",
		"x":                                          "",
		"/relative/art.jpg":                          "",
		"file:///etc/passwd":                         "",
		"ftp://x.example/a.jpg":                      "",
		"https://user:secret@x.example/a.jpg":        "",
		"https:///no-host.jpg":                       "",
		"https://x.example/" + strings.Repeat("a", maxLink): "",
	}

	for raw, want := range tests {
		assert.Equal(t, want, artLink(raw), raw)
	}
}
