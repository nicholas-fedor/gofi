// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestUpdate covers the messages the view handles whether it shows or not: the pages of
// playlists, which ask for the pages still missing, and the tracks of the detail, and none other.
func TestUpdate(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.s.show(&r.listed[0])
	_, gen := r.s.generation()

	rows := designtest.YouTubePlaylistRows()
	full := slices.Repeat([]sources.Album{AlbumOf(&rows[0])}, paging.DefaultPageSize)
	page := sources.Page[sources.Album]{Items: full, Total: 2 * paging.DefaultPageSize}

	r.s.playlists.Request(0)
	r.s.list.Cursor = 90

	cmd, ok := r.s.Update(pageMsg{key: designtest.YouTubeKey, page: page, index: 0, gen: gen})
	assert.True(t, ok)
	assert.NotNil(t, cmd, "the listing asks for the pages still missing")

	cmd, ok = r.s.Update(emptyTracks(designtest.YouTubeKey, designtest.LikedRef, gen))
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = r.s.Update(EditedMsg{Err: nil})
	assert.False(t, ok, "the caller reports the edits")
	assert.Nil(t, cmd)
}
