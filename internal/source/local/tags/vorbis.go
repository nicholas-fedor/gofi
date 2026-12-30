// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"encoding/base64"
	"strings"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// pictureField names the Vorbis comment that holds a picture block, in base64.
const pictureField = "metadata_block_picture"

// addComments sets the fields that Vorbis comments give. Of comments with the same name, the last one counts.
//
// Parameters:
//   - comments: the comments.
func (f fields) addComments(comments metadata.VorbisComment) {
	for _, field := range comments.Fields {
		f[strings.ToLower(field.Name)] = field.Value
	}
}

// addBlock offers the picture of a picture block.
//
// Parameters:
//   - block: the block.
func (c *coverChoice) addBlock(block *metadata.Picture) {
	c.add(block.Type, Picture{MediaType: block.MediaType, Data: block.Data})
}

// addComments offers the pictures in Vorbis comments, which is where Ogg files keep them, up to the front
// cover.
//
// Parameters:
//   - comments: the comments.
func (c *coverChoice) addComments(comments metadata.VorbisComment) {
	for _, value := range comments.Values(pictureField) {
		if c.front {
			return
		}

		stored, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			continue
		}

		block, err := metadata.ParsePicture(stored)
		if err == nil {
			c.addBlock(&block)
		}
	}
}
