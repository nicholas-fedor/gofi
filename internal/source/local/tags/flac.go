// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// flacFields reads the Vorbis comments of a FLAC file, in its own container or in Ogg.
//
// Parameters:
//   - src: the file, at its start.
//   - found: takes the tags.
func flacFields(src *watchedFile, found fields) {
	//nolint:errcheck // Damage ends the tags, and the file keeps a failure.
	blocks, _ := metadata.Read(src, metadata.TypeVorbisComment)

	found.addComments(blocks.VorbisComment)
}

// flacCover reads the pictures of a FLAC file, in its own container or in Ogg. The picture blocks come before
// the pictures in comments.
//
// Parameters:
//   - src: the file, at its start.
//   - choice: takes the pictures.
func flacCover(src *watchedFile, choice *coverChoice) {
	//nolint:errcheck // Damage ends the tags, and the file keeps a failure.
	blocks, _ := metadata.Read(src, metadata.TypePicture, metadata.TypeVorbisComment)

	for index := range blocks.Pictures {
		choice.addBlock(&blocks.Pictures[index])
	}

	choice.addComments(blocks.VorbisComment)
}
