// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestColumns covers the playlists table at the compact layout's width, beside the sidebar as the
// 120x36 board shows it, and at 200 columns. At 200 columns the playlists keep their four columns
// rather than the genre and added columns of the albums. The playlist and the owner never overlap
// the video count, and the length ends one cell before the border.
func TestColumns(t *testing.T) {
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

			columns := columnsOf(&tt.area, accounts.YouTubeKey)

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
			}

			require.Len(t, columns, 4)
			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.nameWidth, widths["Playlist"])
			assert.Equal(t, tt.ownerWidth, widths["Owner"])
			assert.Less(t, cols["Owner"]+widths["Owner"], cols["Videos"], "the owner ends before the count")

			length := columns[3]
			assert.Equal(t, tt.area.Col+tt.area.Width-1, length.Col+length.Width,
				"the length ends one cell before the border")
		})
	}
}

// TestPlaylistRows covers a playlist's row in the table, with its video count in thousands and
// its length in hours. The row shows nothing where the count or the length is unknown. The test
// also covers the playlist's card in the grid, which counts its videos with their noun, and the
// playing marker of both.
func TestPlaylistRows(t *testing.T) {
	t.Parallel()

	liked := AlbumOf(&playlists.YouTubePlaylistRows()[1])
	playing := queue.Item{Source: accounts.YouTubeKey, Ref: "v1", From: library.OriginOf(&liked)}

	row := playlistRow(&liked, &playing)
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287", "96:14:37"}, row.Cells)
	assert.True(t, row.Playing)

	unknown := catalog.Album{Source: accounts.YouTubeKey, Ref: "PLx", Title: "Mix", Artist: ""}
	assert.Equal(t, []string{"Mix", "", "", ""}, playlistRow(&unknown, &playing).Cells)
	assert.False(t, playlistRow(&unknown, &playing).Playing)

	card := cardRow(&liked, &queue.Item{})
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287 videos"}, card.Cells)
	assert.False(t, card.Playing)
	assert.True(t, cardRow(&liked, &playing).Playing)

	server := catalog.Album{Source: designtest.ServerKey, Ref: "pl-1", Title: "Focus", Artist: "nick", Tracks: 64}
	assert.Equal(t, "64 tracks", cardRow(&server, &queue.Item{}).Cells[2], "a server's playlist counts tracks")
}

// TestCountsAndLengths covers the counts and lengths no board shows: an unknown count, the count
// column's title for each kind of source, and a length under an hour, on the hour, under a
// minute or unknown.
func TestCountsAndLengths(t *testing.T) {
	t.Parallel()

	assert.Empty(t, videosText(0))
	assert.Equal(t, "1,287", videosText(1287))
	assert.Equal(t, videosTitle, countTitle(accounts.YouTubeKey))
	assert.Equal(t, tracksTitle, countTitle(designtest.ServerKey))
	assert.Equal(t, tracksTitle, countTitle(accounts.SoundCloudKey), "SoundCloud counts tracks")

	for length, want := range map[time.Duration]string{
		playlists.HMS(27, 48, 10): "27 h 48 min", designtest.MinSec(48, 20): "48 min", playlists.HMS(3, 0, 10): "3 h",
		20 * time.Second: "1 min", 0: "",
	} {
		assert.Equal(t, want, LengthText(length), length.String())
	}
}

// TestSoundCloudRepostsRow covers the Reposts row of a SoundCloud account, whose track count and
// length SoundCloud does not give: its Tracks and Length cells stay blank, while Likes shows the
// count SoundCloud gives.
func TestSoundCloudRepostsRow(t *testing.T) {
	t.Parallel()

	reposts := AlbumOf(&catalog.Playlist{
		Source: accounts.SoundCloudKey, Ref: soundcloud.RepostsRef, Title: "Reposts", Owner: "nick",
	})
	assert.Equal(t, []string{"Reposts", "nick", "", ""}, playlistRow(&reposts, &queue.Item{}).Cells)

	likes := AlbumOf(&catalog.Playlist{
		Source: accounts.SoundCloudKey, Ref: soundcloud.LikesRef, Title: "Likes", Owner: "nick", Count: 286,
	})
	assert.Equal(t, []string{"Likes", "nick", "286", ""}, playlistRow(&likes, &queue.Item{}).Cells)
}

// TestNewPlaylistRow covers the row that ends the list of gofi's own playlists, in text-dim.
func TestNewPlaylistRow(t *testing.T) {
	t.Parallel()

	row := newPlaylistRow()

	assert.Equal(t, []string{NewPlaylistCopy}, row.Cells)
	assert.True(t, row.Pending)
	assert.False(t, row.Playing)
}
