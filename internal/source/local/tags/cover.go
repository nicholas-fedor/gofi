// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// Picture is a picture in a file's tags.
type Picture struct {
	// MediaType is the picture's media type, or "" when the tags name none.
	MediaType string
	// Data is the image, or nil for no picture.
	Data []byte
}

// coverChoice picks the cover from a file's pictures. It takes the first front cover, or else the first
// picture. A picture given only as a link does not count.
type coverChoice struct {
	// cover is the choice so far, or the zero Picture.
	cover Picture
	// front reports whether the choice is a front cover, which no other picture replaces.
	front bool
}

// linkType is the media type of a picture that is given as a link.
const linkType = "-->"

// add offers the next picture.
//
// Parameters:
//   - kind: what the picture shows.
//   - picture: the picture.
func (c *coverChoice) add(kind metadata.PictureType, picture Picture) {
	front := kind == metadata.PictureFrontCover

	switch {
	case c.front, picture.MediaType == linkType, len(picture.Data) == 0:
	case front, c.cover.Data == nil:
		c.cover, c.front = picture, front
	default:
	}
}

// noCover offers nothing, for a file whose tags have no room for pictures.
func noCover(*watchedFile, *coverChoice) {}
