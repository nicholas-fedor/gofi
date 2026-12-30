// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// TestCoverChoice covers which of several pictures is the cover. The first front cover is, or else the first
// picture. A link and an empty picture do not count.
func TestCoverChoice(t *testing.T) {
	t.Parallel()

	const front, other = metadata.PictureFrontCover, metadata.PictureOther

	picture := func(data string) Picture { return Picture{MediaType: "image/png", Data: []byte(data)} }

	var choice coverChoice

	choice.add(front, Picture{MediaType: linkType, Data: []byte("http://x")})
	choice.add(front, picture(""))
	assert.Equal(t, coverChoice{}, choice)

	choice.add(other, picture("first"))
	choice.add(other, picture("second"))
	assert.Equal(t, coverChoice{cover: picture("first"), front: false}, choice)

	choice.add(front, picture("front"))
	choice.add(front, picture("second front"))
	choice.add(other, picture("last"))
	assert.Equal(t, coverChoice{cover: picture("front"), front: true}, choice)
}
