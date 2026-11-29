// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// detailRows draws a detail in a canvas the size of the full layout's main panel, with no
// playback, no covers and the favorites marks holds, and returns its rows.
func detailRows(t *testing.T, s *Detail, marks view.Marks) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(fullWidth, fullHeight, pal.Base)
	frame := view.Frame{Playback: &playback.State{}, Marks: marks, Control: nil, Covers: noCovers{}}

	s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestTrackTable covers the video columns of a playlist's detail.
//
// Beside the sidebar, as the 120x36 board shows them, the channel takes its full width before the
// length. In the compact layout it takes half the room between the title and the length, so the
// title and the channel never overlap. A server's playlist names its artists, and one of gofi's own
// lists adds the source before the length.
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

			s := &Detail{album: catalog.Album{Source: accounts.YouTubeKey}, kinds: &accounts.Accounts{}}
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

	server := trackTable(&tests[0].area, []string{"1"}, &Detail{})
	assert.Equal(t, artistTitle, server.Columns[2].Title, "a server's playlist names its artists")

	cols := trackTable(&tests[0].area, []string{"1"}, &Detail{entries: []playlists.Entry{{}}}).Columns
	require.Len(t, cols, 5, "a gofi playlist adds the source")
	assert.Equal(t, []string{"#", "Title", "Artist", caption.SourceLabel, table.LengthTitle},
		[]string{cols[0].Title, cols[1].Title, cols[2].Title, cols[3].Title, cols[4].Title})
	assert.Equal(t, cols[4].Col-layout.Margin, cols[3].Col+cols[3].Width, "the source ends two cells before the length")
	assert.Less(t, cols[2].Col+cols[2].Width, cols[3].Col, "the artist ends before the source")

	recent := trackTable(&tests[0].area, []string{"♪"}, builtinRig(t, 1).d).Columns
	assert.Empty(t, recent[0].Title, "the # column shows each row's icon")
	assert.Equal(t, playedTitle, recent[4].Title)
	assert.Empty(t, trackTable(&tests[0].area, []string{"♪"}, builtinRig(t, 0).d).Columns[0].Title)
}

// TestDetailText covers a playlist's detail:
//   - Each video's row shows its channel before its length.
//   - The meta row counts the videos and the length in hours, leaving out what is not known.
//   - The loading row names videos.
//   - The footer gives the range of the videos that show.
//   - The queue items name the playlist as where they were queued from and keep their own albums.
//   - The playing marker shows only for an item queued from the playlist.
func TestDetailText(t *testing.T) {
	t.Parallel()

	s := likedRig(t).d
	from := catalog.Origin{Source: accounts.YouTubeKey, Ref: playliststest.LikedRef}
	playing := queue.OfList(s.list.Tracks, from)[playliststest.PlayingVideo]

	row := detailRow(s, playliststest.PlayingVideo, "6", &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "Massive Attack", "6:05"}, row.Cells)
	assert.True(t, row.Playing)

	visible := detail.TrackRows(fullHeight)
	assert.Equal(t, "412 videos  ·  27 h 48 min", meta(s))
	assert.Equal(t, "1–15 of 412", footer(s, visible))
	assert.Equal(t, loadingVideosCopy, loadingText(s))
	assert.Equal(t, table.LoadingTracks, loadingText(&Detail{}))

	s.list.Pos.Cursor = 411
	assert.Equal(t, "398–412 of 412", footer(s, visible), "the range follows the cursor")

	items := s.queue()
	require.Len(t, items, playliststest.LikedVideos)
	assert.Equal(t, library.OriginOf(&s.album), items[0].From)
	assert.Equal(t, s.list.Tracks[0].AlbumRef, items[0].AlbumRef, "a video keeps its own album")

	searched := queue.ItemOf(s.list.Tracks[playliststest.PlayingVideo])
	assert.False(t, detailRow(s, playliststest.PlayingVideo, "6", &searched).Playing,
		"a video played from a search marks no playlist")

	waiting := New(&catalog.Album{Source: accounts.YouTubeKey, Ref: "PLx", Title: "Mix"}, &view.Runtime{},
		&Deps{Kinds: &accounts.Accounts{}})

	assert.Empty(t, meta(waiting), "nothing is known before the videos load")
	assert.Empty(t, footer(waiting, 15))
	assert.Contains(t, strings.Join(detailRows(t, waiting, favoriteRefs{}), "\n"),
		style.GlyphLoading+loadingVideosCopy+style.GlyphPending)
}

// TestDrawDetail covers a playlist's detail drawn as an album: its title and owner, its meta row,
// its videos with their channels, the range of the videos that show in the bottom border, and a
// title that never takes the favorite's mark.
func TestDrawDetail(t *testing.T) {
	t.Parallel()

	s := likedRig(t).d
	rows := detailRows(t, s, favoriteRefs{})

	assert.Contains(t, rows[0], s.album.Title)
	assert.Contains(t, rows[2], s.album.Title+" ")
	assert.NotContains(t, rows[2], style.GlyphFavorite, "a playlist is no favorite")
	assert.Contains(t, rows[3], s.album.Artist)
	assert.Contains(t, rows[5], "412 videos  ·  27 h 48 min")
	assert.Contains(t, rows[11], channelTitle)
	assert.Contains(t, rows[28], "1–15 of 412")

	marked := favoriteRefs{s.list.Tracks[0].Ref: true}
	assert.Contains(t, detailRows(t, s, marked)[13], style.GlyphFavorite, "a favorite video is marked")
}

// TestDrawBuiltinDetails covers the details of gofi's own lists drawn: Favorites with its meta
// row and its key line, Recently played with its Played column, and Favorites with nothing in
// it, which says so.
func TestDrawBuiltinDetails(t *testing.T) {
	t.Parallel()

	none := favoriteRefs{}

	favs := builtinRig(t, 0).d
	frame := strings.Join(detailRows(t, favs, none), "\n")
	assert.Contains(t, frame, "128 tracks  ·  12 albums  ·  5 artists  ·  3 stations")
	assert.Contains(t, frame, favoritesHint)
	assert.Contains(t, frame, caption.SourceLabel)

	recent := builtinRig(t, 1).d
	assert.Contains(t, strings.Join(detailRows(t, recent, none), "\n"), playedTitle)

	favs.favorites, favs.list.Tracks, favs.origins = nil, nil, nil
	assert.Contains(t, strings.Join(detailRows(t, favs, none), "\n"), noFavoritesCopy)
}

// TestDetailRows covers the rows that name why they do not play.
//
// An entry of one of gofi's own playlists whose source is gone is dim and names why in its Source
// column. A SoundCloud track that does not play in full is dim, with why in place of its artist:
// preview only or unavailable.
func TestDetailRows(t *testing.T) {
	t.Parallel()

	late := builtinRig(t, playliststest.OwnCursor).d

	gone := detailRow(late, 4, "5", &queue.Item{})
	assert.Equal(t, []string{"5", "Glory Box", "Portishead", "source removed", "5:06"}, gone.Cells)
	assert.True(t, gone.Pending, "an entry that cannot play is dim")

	pal := designtest.Palette(t)
	cv := canvas.New(fullWidth, fullHeight, pal.Base)
	frame := view.Frame{Playback: &playback.State{}, Marks: favoriteRefs{}, Control: nil, Covers: noCovers{}}
	late.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, pal)

	plain, rendered := strings.Split(cv.Plain(), "\n"), strings.Split(cv.Render(), "\n")
	at := slices.IndexFunc(plain, func(row string) bool { return strings.Contains(row, "source removed") })
	require.GreaterOrEqual(t, at, 0, "the detail shows the entry whose source is gone")

	for _, cell := range gone.Cells {
		col, _, found := designtest.Locate(plain[at:at+1], cell)
		require.True(t, found, cell)
		assert.Equal(t, designtest.SGR(pal.Dim), designtest.CellStyle(t, rendered[at], col), "%s is dim", cell)
	}
	assert.False(t, detailRow(late, 0, "1", &queue.Item{}).Pending)
	assert.Empty(t, detailOrigin(late, playliststest.LateNightTracks), "a row past the names has none")

	sc := soundCloudDetail(t)

	preview := detailRow(sc, 0, "1", &queue.Item{})
	assert.True(t, preview.Pending, "the preview dims")
	assert.Equal(t, []string{"1", "Teaser", "preview only", "0:30"}, preview.Cells)

	blocked := detailRow(sc, 1, "2", &queue.Item{})
	assert.True(t, blocked.Pending)
	assert.Equal(t, "unavailable", blocked.Cells[2])
}

// TestAvailabilityOf covers how much of a track its source lets gofi play: all of it without a
// check, and what the check says otherwise.
func TestAvailabilityOf(t *testing.T) {
	t.Parallel()

	preview := catalog.Track{Source: accounts.SoundCloudKey, Ref: previewRef}

	assert.Equal(t, catalog.Available, library.AvailabilityOf(nil, &preview))
	assert.False(t, library.IsGone(nil, &preview))
	assert.Equal(t, catalog.PreviewOnly, library.AvailabilityOf(soundCloudAvailability, &preview))
	assert.True(t, library.IsGone(soundCloudAvailability, &preview))
}

// TestTrackQueueFrom covers the queue items of a list without its tracks known to be unavailable.
//
// They start at the track under the cursor or the first after it that can play, or past the end
// when none can.
func TestTrackQueueFrom(t *testing.T) {
	t.Parallel()

	open := soundCloudDetail(t)
	items := queue.OfList(open.list.Tracks, library.OriginOf(&open.album))

	// tests lists the cursors with the start each gives.
	tests := []struct {
		name   string
		cursor int
		start  int
	}{
		{"on a preview", 0, 0},
		{"on the track that plays", 2, 0},
		{"past the end", 3, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kept, start := soundCloudDetail(t).openList().Queue(tt.cursor)

			assert.Equal(t, []queue.Item{items[2]}, kept)
			assert.Equal(t, tt.start, start)
		})
	}

	unchecked := soundCloudDetail(t)
	unchecked.gone = nil

	kept, start := unchecked.openList().Queue(1)
	assert.Equal(t, items, kept, "without a check every track plays")
	assert.Equal(t, 1, start)
}

// TestHeldBack covers enter leaving alone a SoundCloud track that does not play in full, while a
// YouTube video found unavailable is no such track.
func TestHeldBack(t *testing.T) {
	t.Parallel()

	open := soundCloudDetail(t)
	assert.True(t, open.heldBack())

	open.list.Pos.Cursor = 2
	assert.False(t, open.heldBack())

	open.list.Pos.Cursor = 0
	open.album.Source = accounts.YouTubeKey
	assert.False(t, open.heldBack(), "enter plays from the next video that can play")
}

// TestPlayOrigins covers the source each play names, as a favorite names its source.
//
// A play whose availability is not known is taken as one that can play.
func TestPlayOrigins(t *testing.T) {
	t.Parallel()

	plays := library.Plays{
		Plays: []history.Play{
			{Source: accounts.YouTubeKey}, {Source: playliststest.GoneServerKey}, {Source: source.RadioKey},
		},
		Found: []availability.Availability{availability.Available, availability.SourceGone},
	}

	assert.Equal(t, []string{"YouTube", "source removed", "Internet radio"}, playOrigins(&plays, sourceName))
}

// TestPlayIcon covers the icon of a play: a station's for a station's play, and a track's for any
// other.
func TestPlayIcon(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"◎", "♪"}, []string{playIcon(source.RadioKey), playIcon(source.LocalKey)})
}

// TestLengthText covers a playlist's length in hours and minutes: over an hour, under an hour, on
// the hour, under a minute and unknown.
func TestLengthText(t *testing.T) {
	t.Parallel()

	for length, want := range map[time.Duration]string{
		playliststest.HMS(27, 48, 10): "27 h 48 min", designtest.MinSec(48, 20): "48 min",
		playliststest.HMS(3, 0, 10): "3 h", 20 * time.Second: "1 min", 0: "",
	} {
		assert.Equal(t, want, LengthText(length), length.String())
	}
}
