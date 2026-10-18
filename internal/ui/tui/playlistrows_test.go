// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestPlaylistColumns covers the playlists table at the compact layout's width, beside the
// sidebar as the 120x36 board shows it, and at 200 columns, where the playlists keep their four
// columns rather than the genre and added columns of the albums. The playlist and the owner
// never overlap the video count, and the length ends one cell before the border.
func TestPlaylistColumns(t *testing.T) {
	t.Parallel()

	// tests lists the inside of the panel at each width, with the first column of each column by
	// title and the widths of the playlist and the owner.
	tests := []struct {
		cols                  map[string]int
		name                  string
		area                  layout.Rect
		nameWidth, ownerWidth int
	}{
		{
			name: "80 columns", area: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15},
			cols:      map[string]int{"Playlist": 3, "Owner": 38, "Videos": 61, "Length": 69},
			nameWidth: 33, ownerWidth: 21,
		},
		{
			name: "120 columns beside the sidebar", area: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			cols:      map[string]int{"Playlist": 27, "Owner": 67, "Videos": 101, "Length": 109},
			nameWidth: table.AlbumMaxWidth, ownerWidth: table.ArtistMaxWidth,
		},
		{
			name: "200 columns beside the Up next panel", area: layout.Rect{Col: 25, Row: 2, Width: 134, Height: 41},
			cols:      map[string]int{"Playlist": 27, "Owner": 67, "Videos": 141, "Length": 149},
			nameWidth: table.AlbumMaxWidth, ownerWidth: table.ArtistMaxWidth,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tbl := table.Table{Columns: playlistColumns(&tt.area, boardYouTubeKey)}

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range tbl.Columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
			}

			require.Len(t, tbl.Columns, 4)
			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.nameWidth, widths["Playlist"])
			assert.Equal(t, tt.ownerWidth, widths["Owner"])
			assert.Less(t, cols["Owner"]+widths["Owner"], cols["Videos"], "the owner ends before the count")

			length := tbl.Columns[3]
			assert.Equal(t, tt.area.Col+tt.area.Width-1, length.Col+length.Width, "the length ends one cell before the border")
		})
	}
}

// TestPlaylistRows covers a playlist's row in the table, with its video count in thousands and
// its length in hours, and nothing where the count or the length is unknown, its card in the
// grid, which counts its videos with their noun, and the playing marker of both.
func TestPlaylistRows(t *testing.T) {
	t.Parallel()

	liked := boardPlaylistPage().Items[1]
	playing := playback.Item{Source: boardYouTubeKey, Ref: "v1", From: playlistOrigin(&liked)}

	row := playlistRow(&liked, &playing)
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287", "96:14:37"}, row.Cells)
	assert.True(t, row.Playing)

	unknown := sources.Album{Source: boardYouTubeKey, Ref: "PLx", Title: "Mix", Artist: ""}
	assert.Equal(t, []string{"Mix", "", "", ""}, playlistRow(&unknown, &playing).Cells)
	assert.False(t, playlistRow(&unknown, &playing).Playing)

	card := playlistCardRow(&liked, &playback.Item{})
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287 videos"}, card.Cells)
	assert.False(t, card.Playing)

	server := sources.Album{Source: designtest.ServerKey, Ref: "pl-1", Title: "Focus", Artist: "nick", Tracks: 64}
	assert.Equal(t, "64 tracks", playlistCardRow(&server, &playback.Item{}).Cells[2], "a server's playlist counts tracks")
}

// TestPlaylistsCopy covers the rows of an empty or loading listing, which name playlists while
// the tab lists them, and the counts and lengths no board shows: one video, an unknown count,
// and a length under an hour, on the hour or under a minute.
func TestPlaylistsCopy(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	lists := newPlaylistsState(t.Context())
	lists.source = youtubeDisplay
	build := func(playlist *sources.Album) table.Row { return playlistCardRow(playlist, &playback.Item{}) }

	rows := albumsview.Rows(lists.playlists, 0, 5, build, playlistEnds(lists), pal)
	require.Len(t, rows, 1)
	assert.Equal(t, "◐ loading playlists from YouTube…", rowText(&rows[0]))

	deliver(lists.playlists, 0, sources.Page[sources.Album]{Items: nil, Total: 0})

	rows = albumsview.Rows(lists.playlists, 0, 5, build, playlistEnds(lists), pal)
	require.Len(t, rows, 1)
	assert.Equal(t, noPlaylistsCopy, rowText(&rows[0]))

	assert.Empty(t, videosText(0))
	assert.Equal(t, videosTitle, countTitle(boardYouTubeKey))
	assert.Equal(t, tracksTitle, countTitle(designtest.ServerKey))

	for length, want := range map[time.Duration]string{
		hms(27, 48, 10): "27 h 48 min", designtest.MinSec(48, 20): "48 min", hms(3, 0, 10): "3 h", 20 * time.Second: "1 min",
		0: "",
	} {
		assert.Equal(t, want, playlistLength(length), length.String())
	}
}

// TestPlaylistsPanel covers the panel of the playlists, whose title reads Playlists with its
// count and keeps the toolbar where the Albums title keeps it, and whose cards in the grid
// count each playlist's videos.
func TestPlaylistsPanel(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")

	spec := albumsview.Panel(playlistsHead(&vw, 96, false, pal), vw.lists.playlists, 96, 0, listRows(36), pal)
	assert.Equal(t, playlistsTitle, spec.Title)
	assert.Equal(t, "14", spec.Count)

	albums, albumsSt, st := designView(t, "albums-120x36-playing.txt"), designtest.HistoryState(), youtubeBoardPlayback()
	top := strings.Split(render(120, 36, &st, &vw, pal).Plain(), "\n")[fullTop]
	albumTop := strings.Split(render(120, 36, &albumsSt, &albums, pal).Plain(), "\n")[fullTop]

	cellOf := func(row string) int { return len([]rune(row[:strings.Index(row, "≡")])) }
	assert.Equal(t, cellOf(albumTop), cellOf(top), "the toolbar keeps its place")

	vw.lists.grid.Toggle(vw.lists.playlists, &vw.lists.list)

	frame := render(120, 36, &st, &vw, pal).Plain()
	assert.Contains(t, frame, "412 videos")
	assert.Contains(t, frame, "1,287 videos")
}

// TestSoundCloudRepostsRow covers the Reposts row of a SoundCloud account, whose track count and
// length SoundCloud does not give: its Tracks and Length cells stay blank, while Likes shows the
// count SoundCloud gives.
func TestSoundCloudRepostsRow(t *testing.T) {
	t.Parallel()

	reposts := playlistAlbum(&sources.Playlist{
		Source: boardSoundCloudKey, Ref: soundcloud.RepostsRef, Title: "Reposts", Owner: boardSoundCloudUser,
	})
	assert.Equal(t, []string{"Reposts", boardSoundCloudUser, "", ""}, playlistRow(&reposts, &playback.Item{}).Cells)

	likes := playlistAlbum(&sources.Playlist{
		Source: boardSoundCloudKey, Ref: soundcloud.LikesRef, Title: "Likes", Owner: boardSoundCloudUser, Count: 286,
	})
	assert.Equal(t, []string{"Likes", boardSoundCloudUser, "286", ""}, playlistRow(&likes, &playback.Item{}).Cells)
	assert.Equal(t, tracksTitle, countTitle(boardSoundCloudKey), "SoundCloud counts tracks")
}

// rowText returns the text of a table row: its first cell, then its note.
func rowText(row *table.Row) string {
	var text strings.Builder

	if len(row.Cells) > 0 {
		text.WriteString(row.Cells[0])
	}

	for _, seg := range row.Note {
		text.WriteString(seg.Text)
	}

	return text.String()
}
