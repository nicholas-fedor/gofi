// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestSortNames covers the sort tags of each tag format: ID3v2.3 and ID3v2.4 frames, the frames
// iTunes writes in ID3v2.2, and Vorbis comments.
//
// The tag reader keys Vorbis comments in lower case. A value counts with its first text alone,
// trimmed, and a file without sort tags has none.
func TestSortNames(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// raw is the raw tags.
		raw map[string]any
		// want is the sort names read.
		want catalog.SortNames
	}{
		{
			name: "id3v2.4",
			raw: map[string]any{
				"TSOT": "Day in the Life, A", "TSOP": "Beatles, The\x00", "TSOA": "Sgt. Pepper",
				"TSO2": "Beatles, The",
			},
			want: catalog.SortNames{
				Title: "Day in the Life, A", Artist: "Beatles, The", Album: "Sgt. Pepper", AlbumArtist: "Beatles, The",
			},
		},
		{
			name: "id3v2.2",
			raw:  map[string]any{"TST": "Title", "TSP": "Artist", "TSA": "Album", "TS2": "Album artist"},
			want: catalog.SortNames{Title: "Title", Artist: "Artist", Album: "Album", AlbumArtist: "Album artist"},
		},
		{
			name: "vorbis",
			raw: map[string]any{
				"titlesort": " Title ", "artistsort": "Artist", "albumsort": "Album", "albumartistsort": "Album artist",
			},
			want: catalog.SortNames{Title: "Title", Artist: "Artist", Album: "Album", AlbumArtist: "Album artist"},
		},
		{
			name: "first of several values",
			raw:  map[string]any{"TSOP": "First\x00Second"},
			want: catalog.SortNames{Title: "", Artist: "First", Album: "", AlbumArtist: ""},
		},
		{
			name: "none",
			raw:  map[string]any{"TIT2": "Title", "TSOP": []byte("not text")},
			want: catalog.SortNames{Title: "", Artist: "", Album: "", AlbumArtist: ""},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, SortNames(fakeMeta{Metadata: nil, raw: tt.raw}))
		})
	}
}
