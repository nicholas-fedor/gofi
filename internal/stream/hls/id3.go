// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"

	"github.com/nicholas-fedor/gofi/internal/audio/id3"
)

// maxTitleFrame is the largest title or artist frame read.
const maxTitleFrame = 64 << 10

// The frames of a segment's ID3 tag that give its title.
const (
	// titleFrame names the title frame.
	titleFrame = "TIT2"
	// artistFrame names the artist frame.
	artistFrame = "TPE1"
	// titleSeparator joins an artist and a title.
	titleSeparator = " - "
)

// id3Title returns the title an ID3v2 tag gives. That is "Artist - Title" when it has both, or the title
// alone.
//
// Parameters:
//   - tag: the whole tag, from its header.
//
// Returns:
//   - string: the title, or "" when the tag gives none.
func id3Title(tag []byte) string {
	limits := map[string]int64{titleFrame: maxTitleFrame, artistFrame: maxTitleFrame}
	limit := func(id string) int64 { return limits[id] }
	texts := make(map[string]string, len(limits))

	for frame, err := range id3.Frames(bytes.NewReader(tag), limit) {
		if err != nil {
			break
		}

		texts[frame.ID] = frame.Text()
	}

	title, artist := texts[titleFrame], texts[artistFrame]

	switch {
	case title == "":
		return ""
	case artist == "":
		return title
	default:
		return artist + titleSeparator + title
	}
}
