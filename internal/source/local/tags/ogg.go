// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"

	"github.com/nicholas-fedor/gofi/internal/audio/header"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// maxCommentPacket is the most of an Ogg file that is read to reach the end of its comments, far past
// comments with cover art.
const maxCommentPacket = 32 << 20

// commentMagics start the comment header of each Ogg codec other than FLAC whose files have tags.
var commentMagics = []string{"\x03vorbis", "OpusTags"}

// oggFields reads the comments of an Ogg Vorbis or Opus file.
//
// Parameters:
//   - src: the file, at its start.
//   - found: takes the tags.
func oggFields(src *watchedFile, found fields) {
	found.addComments(oggComments(src))
}

// oggCover reads the pictures in the comments of an Ogg Vorbis or Opus file.
//
// Parameters:
//   - src: the file, at its start.
//   - choice: takes the pictures.
func oggCover(src *watchedFile, choice *coverChoice) {
	choice.addComments(oggComments(src))
}

// oggComments reads the comment header of an Ogg file, which is the first packet of any of its streams that
// starts as one.
//
// Parameters:
//   - src: the file, at its start.
//
// Returns:
//   - metadata.VorbisComment: the comments up to where they are damaged, or none when no whole comment
//     header is in the first 32 MiB of the file.
func oggComments(src *watchedFile) metadata.VorbisComment {
	// The unfinished packet of each stream, by its number.
	unfinished := make(map[uint32][]byte)

	for read := 0; read < maxCommentPacket; {
		page, err := header.ReadOggPage(src)
		if err != nil {
			break
		}

		read += page.Length

		// A page that does not continue a packet drops the unfinished one.
		var packet []byte

		if page.ContinuesPacket() {
			packet = unfinished[page.Serial]
		}

		for segment, ends := range page.Segments() {
			packet = append(packet, segment...)

			if !ends {
				continue
			}

			if body, found := commentBody(packet); found {
				comments, _ := metadata.ParseVorbisComment(body) //nolint:errcheck // Damage ends the comments.

				return comments
			}

			packet = nil
		}

		unfinished[page.Serial] = packet
	}

	return metadata.VorbisComment{}
}

// commentBody returns the comments in a packet.
//
// Parameters:
//   - packet: the packet.
//
// Returns:
//   - []byte: the comments, after the codec's magic.
//   - bool: whether the packet is a comment header.
func commentBody(packet []byte) ([]byte, bool) {
	for _, magic := range commentMagics {
		if body, ok := bytes.CutPrefix(packet, []byte(magic)); ok {
			return body, true
		}
	}

	return nil, false
}
