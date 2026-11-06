// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

	_, ok = r.s.Update(editedMsg{err: nil})
	assert.True(t, ok, "the view lands its edits")
}

// TestUpdateChanged covers the view following a change to the playlists, the favorites or the
// plays while it lists gofi's own lists, and leaving a change to the stations.
func TestUpdateChanged(t *testing.T) {
	t.Parallel()

	r, _, _ := ownRig(t)

	for _, kind := range []changes.Kind{changes.KindPlaylists, changes.KindFavorites, changes.KindHistory} {
		cmd, ok := r.s.Update(view.ChangedMsg{Kind: kind})
		assert.True(t, ok, "%v", kind)
		assert.NotNil(t, cmd, "%v lists them again", kind)
	}

	_, ok := r.s.Update(view.ChangedMsg{Kind: changes.KindStations})
	assert.False(t, ok)
}

// TestUpdateTabKey covers a tab's key closing the playlist detail, so the Playlists key goes back
// to the listing.
func TestUpdateTabKey(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	require.True(t, r.s.Detailed())

	cmd, ok := r.s.Update(view.TabKeyMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.s.Detailed())
}
