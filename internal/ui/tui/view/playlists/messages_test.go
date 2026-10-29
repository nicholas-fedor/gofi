// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestUpdate covers the messages the view handles whether it shows or not. The pages of playlists
// ask for the pages still missing. The tracks of the detail land too. The view handles no other
// message.
func TestUpdate(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.s.show(&r.listed[0])
	_, gen := r.s.generation()

	rows := designtest.YouTubePlaylistRows()
	full := slices.Repeat([]media.Album{AlbumOf(&rows[0])}, paging.DefaultPageSize)
	page := media.Page[media.Album]{Items: full, Total: 2 * paging.DefaultPageSize}

	_ = r.s.Load()

	_, ok := r.s.Update(pageMsg{
		Err: nil, Key: designtest.YouTubeKey, Page: page, Index: 0, Gen: gen,
	})
	assert.True(t, ok)

	r.s.playlists.Point(90)
	assert.NotNil(t, r.s.Load(), "the listing asks for the pages still missing")

	cmd, ok := r.s.Update(emptyTracks(designtest.YouTubeKey, designtest.LikedRef, gen))
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = r.s.Update(EditedMsg{Err: nil})
	assert.False(t, ok, "the caller reports the edits")
	assert.Nil(t, cmd)
}
