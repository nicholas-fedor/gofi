// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
)

// TestID3Title covers the titles of the ID3 tags packed audio segments start with:
//   - the artist and the title joined.
//   - the title alone, before or after a frame of another kind.
//   - a tag with neither or with the artist alone.
//   - bytes that are not a tag.
func TestID3Title(t *testing.T) {
	t.Parallel()

	priv := append([]byte("PRIV"), 0, 0, 0, 4, 0, 0, 'a', 'b', 'c', 'd')

	for name, tt := range map[string]struct {
		tag  []byte
		want string
	}{
		"artist and title": {tag: id3v24(textFrame("TPE1", "Bonobo"), textFrame("TIT2", "Kerala")), want: "Bonobo - Kerala"},
		"title alone":      {tag: id3v24(priv, textFrame("TIT2", "Kerala")), want: "Kerala"},
		"artist alone":     {tag: id3v24(textFrame("TPE1", "Bonobo")), want: ""},
		"no frames":        {tag: id3v24(), want: ""},
		"v2.2":             {tag: id3test.Tag(2, 0, []byte("TT2\x00\x00\x07\x00Kerala")), want: "Kerala"},
		"not a tag":        {tag: []byte("TAG not id3 at all"), want: ""},
		"none":             {tag: nil, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, id3Title(tt.tag))
		})
	}
}
