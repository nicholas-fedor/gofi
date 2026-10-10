// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestPlaylistTrackTable covers the video columns of a playlist's detail: beside the sidebar as
// the 120x36 board shows them, the channel takes its full width before the length, and in the
// compact layout it takes half the room between the title and the length, so the title and the
// channel never overlap.
func TestPlaylistTrackTable(t *testing.T) {
	t.Parallel()

	// tests lists the part of the panel the table takes, with the first column of each column by
	// title and the widths of the title and the channel.
	tests := []struct {
		cols                     map[string]int
		name                     string
		area                     rect
		titleWidth, channelWidth int
	}{
		{
			name: "120 columns beside the sidebar", area: rect{col: 25, row: 12, width: 94, height: 17},
			cols:       map[string]int{"#": 26, "Title": 31, "Channel": 76, "Length": 112},
			titleWidth: 43, channelWidth: detailChannelWidth,
		},
		{
			name: "80 columns", area: rect{col: 1, row: 13, width: 78, height: 5},
			cols:       map[string]int{"#": 2, "Title": 7, "Channel": 39, "Length": 72},
			titleWidth: 30, channelWidth: 31,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tbl := detailTable(&tt.area, &albumDetailState{playlist: true}, []string{"1", "412"})

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range tbl.columns {
				cols[col.title], widths[col.title] = col.col, col.width
			}

			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.titleWidth, widths["Title"])
			assert.Equal(t, tt.channelWidth, widths["Channel"])
			assert.Less(t, cols["Title"]+widths["Title"], cols["Channel"], "the title ends before the channel")
		})
	}

	album := detailTable(&tests[0].area, &albumDetailState{}, []string{"1"})
	assert.Len(t, album.columns, 3, "an album's detail shows no channel")
}

// TestPlaylistDetailText covers a playlist's detail: each video's row shows its channel before
// its length, the meta row counts the videos and the length in hours, leaving out what is not
// known, the loading row names videos, the footer gives the range of the videos that show, and
// the queue items name the playlist as their album.
func TestPlaylistDetailText(t *testing.T) {
	t.Parallel()

	detail := likedMusicDetail(t)
	video := &detail.tracks[boardPlayingVideo]
	playing := playlistQueue(detail.tracks, boardLikedRef)[boardPlayingVideo]

	row := detailRow(detail, "6", video, &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "Massive Attack", "6:05"}, row.cells)
	assert.True(t, row.playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "6:05"}, detailRow(&albumDetailState{}, "6", video, &playing).cells)

	assert.Equal(t, "412 videos  ·  27 h 48 min", detailMeta(detail))
	assert.Equal(t, "1–15 of 412", playlistFooter(detail, detailTrackRows(panelHeight(36))))
	assert.Equal(t, loadingVideosCopy, detailLoadingCopy(detail))
	assert.Equal(t, loadingTracksCopy, detailLoadingCopy(&albumDetailState{}))

	detail.pos = list{cursor: 411, offset: 0}
	assert.Equal(t, "398–412 of 412", playlistFooter(detail, detailTrackRows(panelHeight(36))), "the range follows the cursor")

	items := detail.queue()
	require.Len(t, items, boardLikedVideos)
	assert.Equal(t, boardLikedRef, items[0].AlbumRef)

	waiting := newAlbumDetail(&sources.Album{Source: boardYouTubeKey, Ref: "PLx", Title: "Mix"}, nil, nil)
	waiting.playlist = true

	assert.Empty(t, detailMeta(waiting), "nothing is known before the videos load")
	assert.Empty(t, playlistFooter(waiting, 15))

	cv := detailCanvas(t, waiting, &playback.State{}, detailPanelWidth, detailPanelHeight)
	assert.Contains(t, cv.Plain(), glyphLoading+loadingVideosCopy+glyphPending)
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail,
// which play and add its videos as items that name the playlist as their album.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistQueue(lister.videos, boardLikedRef)

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, keyRune(']'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.NotNil(t, m.view.detail)

	cmd := detailPlayZone{shuffle: false}.click(m)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok := m.view.detail.key(addAlbumKey)
	require.True(t, ok)
	assert.Nil(t, cmd())
}
