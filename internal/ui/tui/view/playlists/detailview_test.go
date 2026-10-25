// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// detailRows draws a detail in a canvas the size of the full layout's main panel, with no
// playback, and returns its rows.
func detailRows(t *testing.T, s *detail, look *Look) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(fullWidth, fullHeight, pal.Base)

	drawDetail(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, s, &playback.State{}, look, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestTrackTable covers the video columns of a playlist's detail: beside the sidebar as the
// 120x36 board shows them, the channel takes its full width before the length, and in the
// compact layout it takes half the room between the title and the length, so the title and the
// channel never overlap. A server's playlist names its artists, and one of gofi's own lists adds
// the source before the length.
func TestTrackTable(t *testing.T) {
	t.Parallel()

	// tests lists the part of the panel the table takes, with the first column of each column by
	// title and the widths of the title and the channel.
	tests := []struct {
		cols                     map[string]int
		name                     string
		area                     layout.Rect
		titleWidth, channelCells int
	}{
		{
			name: "120 columns beside the sidebar", area: layout.Rect{Col: 25, Row: 12, Width: 94, Height: 17},
			cols:       map[string]int{"#": 26, "Title": 31, "Channel": 76, "Length": 112},
			titleWidth: 43, channelCells: channelWidth,
		},
		{
			name: "80 columns", area: layout.Rect{Col: 1, Row: 13, Width: 78, Height: 5},
			cols:       map[string]int{"#": 2, "Title": 7, "Channel": 39, "Length": 72},
			titleWidth: 30, channelCells: 31,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &detail{album: sources.Album{Source: designtest.YouTubeKey}}
			tbl := trackTable(&tt.area, []string{"1", "412"}, s)

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range tbl.Columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
			}

			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.titleWidth, widths["Title"])
			assert.Equal(t, tt.channelCells, widths["Channel"])
			assert.Less(t, cols["Title"]+widths["Title"], cols["Channel"], "the title ends before the channel")
		})
	}

	server := trackTable(&tests[0].area, []string{"1"}, &detail{})
	assert.Equal(t, artistTitle, server.Columns[2].Title, "a server's playlist names its artists")

	cols := trackTable(&tests[0].area, []string{"1"}, &detail{entries: []playlists.Entry{{}}}).Columns
	require.Len(t, cols, 5, "a gofi playlist adds the source")
	assert.Equal(t, []string{"#", "Title", "Artist", nowplaying.SourceLabel, table.LengthTitle},
		[]string{cols[0].Title, cols[1].Title, cols[2].Title, cols[3].Title, cols[4].Title})
	assert.Equal(t, cols[4].Col-layout.Margin, cols[3].Col+cols[3].Width, "the source ends two cells before the length")
	assert.Less(t, cols[2].Col+cols[2].Width, cols[3].Col, "the artist ends before the source")

	recent := trackTable(&tests[0].area, []string{"♪"}, builtinRig(t, 1).s.detail).Columns
	assert.Empty(t, recent[0].Title, "the # column shows each row's icon")
	assert.Equal(t, playedTitle, recent[4].Title)
	assert.Empty(t, trackTable(&tests[0].area, []string{"♪"}, builtinRig(t, 0).s.detail).Columns[0].Title)
}

// TestDetailText covers a playlist's detail: each video's row shows its channel before its
// length, the meta row counts the videos and the length in hours, leaving out what is not known,
// the loading row names videos, the footer gives the range of the videos that show, the queue
// items name the playlist as where they were queued from and keep their own albums, and the
// playing marker shows only for an item queued from the playlist.
func TestDetailText(t *testing.T) {
	t.Parallel()

	s := likedRig(t).s.detail
	from := media.Origin{Source: designtest.YouTubeKey, Ref: designtest.LikedRef}
	playing := queueOf(s.list.Tracks, from)[designtest.PlayingVideo]

	row := detailRow(s, designtest.PlayingVideo, "6", &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "Massive Attack", "6:05"}, row.Cells)
	assert.True(t, row.Playing)

	visible := albumdetail.TrackRows(fullHeight)
	assert.Equal(t, "412 videos  ·  27 h 48 min", meta(s))
	assert.Equal(t, "1–15 of 412", footer(s, visible))
	assert.Equal(t, loadingVideosCopy, loadingText(s))
	assert.Equal(t, table.LoadingTracks, loadingText(&detail{}))

	s.list.Pos.Cursor = 411
	assert.Equal(t, "398–412 of 412", footer(s, visible), "the range follows the cursor")

	items := s.queue()
	require.Len(t, items, designtest.LikedVideos)
	assert.Equal(t, originOf(&s.album), items[0].From)
	assert.Equal(t, s.list.Tracks[0].AlbumRef, items[0].AlbumRef, "a video keeps its own album")

	searched := s.list.Tracks[designtest.PlayingVideo].Item()
	assert.False(t, detailRow(s, designtest.PlayingVideo, "6", &searched).Playing,
		"a video played from a search marks no playlist")

	waiting := newDetail(&sources.Album{Source: designtest.YouTubeKey, Ref: "PLx", Title: "Mix"}, &Deps{})

	assert.Empty(t, meta(waiting), "nothing is known before the videos load")
	assert.Empty(t, footer(waiting, 15))
	assert.Contains(t, strings.Join(detailRows(t, waiting, boardLook(designtest.Palette(t), "")), "\n"),
		style.GlyphLoading+loadingVideosCopy+style.GlyphPending)
}

// TestDrawDetail covers a playlist's detail drawn as an album: its title and owner, its meta row,
// its videos with their channels, the range of the videos that show in the bottom border, and a
// title that never takes the favorite's mark.
func TestDrawDetail(t *testing.T) {
	t.Parallel()

	s := likedRig(t).s.detail
	rows := detailRows(t, s, boardLook(designtest.Palette(t), ""))

	assert.Contains(t, rows[0], s.album.Title)
	assert.Contains(t, rows[2], s.album.Title+" ")
	assert.NotContains(t, rows[2], style.GlyphFavorite, "a playlist is no favorite")
	assert.Contains(t, rows[3], s.album.Artist)
	assert.Contains(t, rows[5], "412 videos  ·  27 h 48 min")
	assert.Contains(t, rows[11], channelTitle)
	assert.Contains(t, rows[28], "1–15 of 412")

	look := boardLook(designtest.Palette(t), "")
	look.Favorites = favoriteRefs{s.list.Tracks[0].Ref: true}
	assert.Contains(t, detailRows(t, s, look)[13], style.GlyphFavorite, "a favorite video is marked")
}

// TestDrawBuiltinDetails covers the details of gofi's own lists drawn: Favorites with its meta
// row and its key line, Recently played with its Played column, and Favorites with nothing in
// it, which says so.
func TestDrawBuiltinDetails(t *testing.T) {
	t.Parallel()

	look := boardLook(designtest.Palette(t), "")

	favs := builtinRig(t, 0).s.detail
	frame := strings.Join(detailRows(t, favs, look), "\n")
	assert.Contains(t, frame, "128 tracks  ·  12 albums  ·  5 artists  ·  3 stations")
	assert.Contains(t, frame, favoritesHint)
	assert.Contains(t, frame, nowplaying.SourceLabel)

	recent := builtinRig(t, 1).s.detail
	assert.Contains(t, strings.Join(detailRows(t, recent, look), "\n"), playedTitle)

	favs.favorites, favs.list.Tracks, favs.origins = nil, nil, nil
	assert.Contains(t, strings.Join(detailRows(t, favs, look), "\n"), noFavoritesCopy)
}

// TestDetailRows covers the rows that name why they do not play: an entry of one of gofi's own
// playlists whose source is gone, dim and naming why in its Source column, and a SoundCloud track
// that does not play in full, dim with why in place of its artist, preview only or unavailable.
func TestDetailRows(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	late := builtinRig(t, designtest.OwnCursor).s.detail

	gone := detailRow(late, 4, "5", &playback.Item{})
	assert.Equal(t, []string{"5", "Glory Box", "Portishead", "source removed", "5:06"}, gone.Cells)
	assert.Equal(t, table.Styles{
		Primary: pal.Dim, Secondary: pal.Dim, Other: pal.Dim, Marker: pal.Dim,
		Favorite: pal.Style(theme.Accent, theme.Background, false),
	}, albumdetail.TrackStyles(&gone, pal), "an entry that cannot play is dim")
	assert.False(t, detailRow(late, 0, "1", &playback.Item{}).Pending)
	assert.Empty(t, detailOrigin(late, designtest.LateNightTracks), "a row past the names has none")

	sc := soundCloudDetail(t)

	preview := detailRow(sc, 0, "1", &playback.Item{})
	assert.True(t, preview.Pending, "the preview dims")
	assert.Equal(t, []string{"1", "Teaser", "preview only", "0:30"}, preview.Cells)

	blocked := detailRow(sc, 1, "2", &playback.Item{})
	assert.True(t, blocked.Pending)
	assert.Equal(t, "unavailable", blocked.Cells[2])
}
