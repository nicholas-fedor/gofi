// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"strings"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The raw names of each sort tag, as the tag reader keys them: the ID3v2.3 and ID3v2.4 frame,
// the frame iTunes writes in ID3v2.2, and the Vorbis comment in lower case. The tag reader skips
// the sort atoms of MP4 files.
var (
	// titleSortTags sort a track's title.
	titleSortTags = []string{"TSOT", "TST", "titlesort"}
	// artistSortTags sort a track's artist.
	artistSortTags = []string{"TSOP", "TSP", "artistsort"}
	// albumSortTags sort an album's title.
	albumSortTags = []string{"TSOA", "TSA", "albumsort"}
	// albumArtistSortTags sort an album's artist.
	albumArtistSortTags = []string{"TSO2", "TS2", "albumartistsort"}
)

// SortNames returns the sort tags of a file, such as ARTISTSORT.
//
// Parameters:
//   - meta: the file's tags.
//
// Returns:
//   - catalog.SortNames: the sort names, each "" when the file has no such tag.
func SortNames(meta tag.Metadata) catalog.SortNames {
	raw := meta.Raw()

	return catalog.SortNames{
		Title:       sortTag(raw, titleSortTags),
		Artist:      sortTag(raw, artistSortTags),
		Album:       sortTag(raw, albumSortTags),
		AlbumArtist: sortTag(raw, albumArtistSortTags),
	}
}

// sortTag returns the first text of the first of names that raw holds as text, trimmed. An
// ID3v2.4 frame separates several texts with NUL bytes.
//
// Parameters:
//   - raw: the raw tags.
//   - names: the tag's raw names.
//
// Returns:
//   - string: the text, or "" when raw holds none of them.
func sortTag(raw map[string]any, names []string) string {
	for _, name := range names {
		text, ok := raw[name].(string)
		if !ok {
			continue
		}

		first, _, _ := strings.Cut(text, "\x00")
		if first = strings.TrimSpace(first); first != "" {
			return first
		}
	}

	return ""
}
