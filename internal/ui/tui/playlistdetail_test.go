// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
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
		area                     layout.Rect
		titleWidth, channelWidth int
	}{
		{
			name: "120 columns beside the sidebar", area: layout.Rect{Col: 25, Row: 12, Width: 94, Height: 17},
			cols:       map[string]int{"#": 26, "Title": 31, "Channel": 76, "Length": 112},
			titleWidth: 43, channelWidth: detailChannelWidth,
		},
		{
			name: "80 columns", area: layout.Rect{Col: 1, Row: 13, Width: 78, Height: 5},
			cols:       map[string]int{"#": 2, "Title": 7, "Channel": 39, "Length": 72},
			titleWidth: 30, channelWidth: 31,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			detail := &playlistDetail{album: sources.Album{Source: boardYouTubeKey}}
			tbl := playlistTrackTable(&tt.area, []string{"1", "412"}, detail)

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range tbl.Columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
			}

			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.titleWidth, widths["Title"])
			assert.Equal(t, tt.channelWidth, widths["Channel"])
			assert.Less(t, cols["Title"]+widths["Title"], cols["Channel"], "the title ends before the channel")
		})
	}

	server := playlistTrackTable(&tests[0].area, []string{"1"}, &playlistDetail{})
	assert.Equal(t, "Artist", server.Columns[2].Title, "a server's playlist names its artists")

	own := &playlistDetail{entries: []playlists.Entry{{}}}
	cols := playlistTrackTable(&tests[0].area, []string{"1"}, own).Columns
	require.Len(t, cols, 5, "a gofi playlist adds the source")
	assert.Equal(t, []string{"#", "Title", "Artist", nowplaying.SourceLabel, table.LengthTitle},
		[]string{cols[0].Title, cols[1].Title, cols[2].Title, cols[3].Title, cols[4].Title})
	assert.Equal(t, cols[4].Col-layout.Margin, cols[3].Col+cols[3].Width, "the source ends two cells before the length")
	assert.Less(t, cols[2].Col+cols[2].Width, cols[3].Col, "the artist ends before the source")
}

// TestPlaylistDetailText covers a playlist's detail: each video's row shows its channel before
// its length, the meta row counts the videos and the length in hours, leaving out what is not
// known, the loading row names videos, the footer gives the range of the videos that show, the
// queue items name the playlist as where they were queued from and keep their own albums, and the
// playing marker shows only for an item queued from the playlist.
func TestPlaylistDetailText(t *testing.T) {
	t.Parallel()

	detail := likedMusicDetail(t)
	playing := playlistQueue(detail.list.Tracks, playback.Origin{Source: boardYouTubeKey, Ref: boardLikedRef})[boardPlayingVideo]

	row := detailRow(detail, boardPlayingVideo, "6", &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "Massive Attack", "6:05"}, row.Cells)
	assert.True(t, row.Playing)

	assert.Equal(t, "412 videos  ·  27 h 48 min", playlistMeta(detail))
	assert.Equal(t, "1–15 of 412", playlistFooter(detail, albumdetail.TrackRows(panelHeight(36))))
	assert.Equal(t, loadingVideosCopy, detailLoadingCopy(detail))
	assert.Equal(t, table.LoadingTracks, detailLoadingCopy(&playlistDetail{}))

	detail.list.Pos = paging.Position{Cursor: 411, Offset: 0}
	assert.Equal(t, "398–412 of 412", playlistFooter(detail, albumdetail.TrackRows(panelHeight(36))),
		"the range follows the cursor")

	items := detail.queue()
	require.Len(t, items, boardLikedVideos)
	assert.Equal(t, playlistOrigin(&detail.album), items[0].From)
	assert.Equal(t, detail.list.Tracks[0].AlbumRef, items[0].AlbumRef, "a video keeps its own album")

	searched := detail.list.Tracks[boardPlayingVideo].Item()
	assert.False(t, detailRow(detail, boardPlayingVideo, "6", &searched).Playing,
		"a video played from a search marks no playlist")

	waiting := newPlaylistDetail(&sources.Album{Source: boardYouTubeKey, Ref: "PLx", Title: "Mix"}, nil, nil)

	assert.Empty(t, playlistMeta(waiting), "nothing is known before the videos load")
	assert.Empty(t, playlistFooter(waiting, 15))

	pal := designtest.Palette(t)
	panel := designtest.DetailPanel()
	cv := canvas.New(panel.Width, panel.Height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: panel.Width, Height: panel.Height}

	drawPlaylistDetail(cv, &area, waiting, &playback.State{}, nil, &favoriteMarks{}, pal)
	assert.Contains(t, cv.Plain(), style.GlyphLoading+loadingVideosCopy+style.GlyphPending)
}

// TestPlaylistDetailButtons covers the Play and Add to queue buttons of a playlist's detail,
// which play and add its videos as items that name the playlist as where they were queued from.
func TestPlaylistDetailButtons(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistQueue(lister.videos, playback.Origin{Source: boardYouTubeKey, Ref: boardLikedRef})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.NotNil(t, m.view.lists.detail)

	cmd, ok := m.playlistDetailClick(albumdetail.PlayZone{Shuffle: false})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, ok = m.view.lists.detail.key(keymap.AddAlbum)
	require.True(t, ok)
	assert.Nil(t, cmd())
}

// TestSoundCloudDetailRows covers a SoundCloud playlist's tracks that do not play in full: their
// rows dim with why in the Artist column, preview only or unavailable, enter and a on them play
// and queue nothing, and playing the playlist leaves them out.
func TestSoundCloudDetailRows(t *testing.T) {
	t.Parallel()

	likes := sources.Album{Source: boardSoundCloudKey, Ref: "likes", Title: "Likes", Artist: boardSoundCloudUser}
	detail := newPlaylistDetail(&likes, nil, nil)
	detail.gone = boardAvailability
	detail.list.Tracks = []sources.Track{
		{Source: boardSoundCloudKey, Ref: boardPreviewRef, Title: "Teaser", Artist: "label", Duration: designtest.MinSec(0, 30)},
		{Source: boardSoundCloudKey, Ref: boardBlockedRef, Title: "Locked Away", Artist: "label", Duration: designtest.MinSec(4, 0)},
		{Source: boardSoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive", Artist: "coastals"},
	}
	detail.list.Loaded = true

	preview := detailRow(detail, 0, "1", &playback.Item{})
	assert.True(t, preview.Pending, "the preview dims")
	assert.Equal(t, []string{"1", "Teaser", "preview only", "0:30"}, preview.Cells)

	blocked := detailRow(detail, 1, "2", &playback.Item{})
	assert.True(t, blocked.Pending)
	assert.Equal(t, "unavailable", blocked.Cells[2])

	assert.Nil(t, detail.play(), "enter on a preview plays nothing")
	assert.Nil(t, detail.addTrack(), "a on a preview queues nothing")

	items := detail.queue()
	require.Len(t, items, 1, "playing the playlist leaves the held-back tracks out")
	assert.Equal(t, "soundcloud:tracks:1", items[0].Ref)
}
