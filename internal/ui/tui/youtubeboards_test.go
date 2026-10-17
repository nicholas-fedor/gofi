// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// The YouTube source of the YouTube boards.
const (
	// boardYouTubeKey is the key of the boards' YouTube source.
	boardYouTubeKey = "youtube:5"
	// boardLikedRef is the Ref of Liked Music, the playlist the boards play from.
	boardLikedRef = "LM"
	// boardLikedVideos is how many videos Liked Music holds.
	boardLikedVideos = 412
	// boardPlaylistCount is how many playlists the boards' YouTube account keeps.
	boardPlaylistCount = 14
	// boardPlayingVideo is the index of Dissolved Girl among Liked Music's videos.
	boardPlayingVideo = 5
)

// youtubeBoard sets up the TUI state of the YouTube boards, which list the source menu boards'
// sources with YouTube after them, connected and counting its 14 playlists, and show the
// Playlists view on YouTube: listing the playlists, with the source menu open over them, with
// Liked Music's detail over them, or under the search for "teardrop" of every source, which
// YouTube answered with ten videos and ten playlists. The 80x24 board lists the playlists in the
// compact layout.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a YouTube board.
func youtubeBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "playlists-120x36", "playlists-120x36-loading":
		// The boards list the playlists alone, the second while the current video opens.
	case "playlists-120x36-source-menu", "playlists-80x24":
		// The boards highlight Late Night Trip Hop, the third playlist.
		vw.lists.shelf.albumList.Cursor = 2
	case "playlist-detail-120x36":
		vw.lists.shelf.detail = likedMusicDetail(t)
	case "search-120x36-youtube":
		vw.search = youtubeSearchState(t, searchRows(36))
		vw.searching = true
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab, vw.active = tabPlaylists, len(vw.lineup)-1

	if vw.searching {
		// The search counts albums, which YouTube lists none of.
		vw.lineup = withCounts(vw.lineup, map[string]int{sources.LocalKey: menuLocalCount, designtest.ServerKey: menuServerCount})
	}
	vw.lists.key, vw.lists.shelf.source = boardYouTubeKey, youtubeDisplay

	deliver(vw.lists.shelf.albums, 0, boardPlaylistPage())

	if board == "playlists-120x36-source-menu" {
		vw.menu = sourceMenu{entries: boardPlaylistMenu(), cursor: len(boardPlaylistMenu()) - 1, open: true}
	}

	return true
}

// playlistsLineup returns the sources the Playlists boards' sidebar lists: the source menu boards'
// sources with YouTube after them, connected, each counting its playlists once the Playlists view
// listed them, as Navidrome's 11 and YouTube's 14 are. The local files keep no playlists.
func playlistsLineup() []menuEntry {
	lineup := append(designMenu(), menuEntry{
		key: boardYouTubeKey, name: youtubeDisplay, count: 0, status: StatusConnected, counted: false,
	})

	return withCounts(lineup, map[string]int{designtest.ServerKey: boardServerPlaylists, boardYouTubeKey: boardPlaylistCount})
}

// boardPlaylistMenu returns the sources the Playlists view's source menu board lists: gofi's own
// playlists, connected and not counted yet, the servers, which count their playlists once listed,
// as Navidrome's 11 are, and YouTube's 14.
func boardPlaylistMenu() []menuEntry {
	lineup := playlistsLineup()
	menu := make([]menuEntry, 0, len(lineup))
	menu = append(menu, menuEntry{key: sources.PlaylistsKey, name: ownName, count: 0, status: StatusConnected, counted: false})

	for _, entry := range lineup[1:] {
		entry.count, entry.counted = 0, false

		switch entry.key {
		case designtest.ServerKey:
			entry.count, entry.counted = boardServerPlaylists, true
		case boardYouTubeKey:
			entry.count, entry.counted = boardPlaylistCount, true
		default:
			// The other servers have not been listed.
		}

		menu = append(menu, entry)
	}

	return menu
}

// boardPlaylistPage returns the page of the 14 playlists the Playlists board lists, as the view
// holds them: Liked Music first, then the account's other playlists and the ones it saved.
func boardPlaylistPage() sources.Page[sources.Album] {
	// playlists lists the board's rows with their video counts and lengths.
	playlists := []struct {
		title, owner string
		length       time.Duration
		videos       int
	}{
		{"Liked Music", "nick", hms(27, 48, 10), boardLikedVideos},
		{"Liked Videos", "nick", hms(96, 14, 37), 1287},
		{"Late Night Trip Hop", "nick", hms(3, 21, 40), 48},
		{"KEXP Live Performances", "KEXP", hms(98, 41, 12), 268},
		{"Boiler Room: Ambient", "Boiler Room", hms(41, 52, 8), 34},
		{"Warp Records Essentials", "Warp Records", hms(4, 6, 31), 52},
		{"COLORS SHOW", "COLORS", hms(5, 38, 22), 96},
		{"Blue Note Classics", "Blue Note Records", hms(6, 2, 47), 75},
		{"Solid Steel Radio Shows", "Ninja Tune", hms(17, 44, 9), 18},
		{"Running", "nick", hms(1, 58, 44), 31},
		{"Sunday Morning Jazz", "nick", hms(2, 14, 5), 26},
		{"Chillhop Essentials Summer 2026", "Chillhop Music", hms(1, 42, 18), 40},
		{"Ambient Works", "nick", hms(3, 48, 51), 22},
		{"Tiny Desk Concerts", "NPR Music", hms(51, 9, 37), 186},
	}

	rows := make([]sources.Album, 0, len(playlists))

	for i, each := range playlists {
		ref := fmt.Sprintf("PLboard%02d", i)
		if i == 0 {
			ref = boardLikedRef
		}

		rows = append(rows, playlistAlbum(&sources.Playlist{
			Source: boardYouTubeKey, Ref: ref, Title: each.title, Owner: each.owner, Count: each.videos,
			Duration: each.length,
		}))
	}

	return sources.Page[sources.Album]{Items: rows, Total: len(rows)}
}

// likedMusicDetail returns Liked Music's detail as the playlist board shows it: its 412 videos
// loaded, the first 15 of them the board's, with the cursor on the first.
func likedMusicDetail(t *testing.T) *albumDetailState {
	t.Helper()

	liked := boardPlaylistPage().Items[0]

	detail := newAlbumDetail(&liked, mocks.NewMockControls(t), nil)
	detail.playlist = true
	detail.resize(panelHeight(36))

	detail.land(&albumTracksMsg{key: boardYouTubeKey, ref: boardLikedRef, tracks: likedVideos(), playlist: true})
	require.True(t, detail.loaded)

	return detail
}

// likedVideos returns Liked Music's 412 videos: the 15 the playlist board shows, by their
// channels, then more of the same to fill the playlist.
func likedVideos() []sources.Track {
	// shown lists the videos the board shows, in playlist order.
	shown := []struct {
		title, channel string
		length         time.Duration
	}{
		{"Teardrop", "Massive Attack", designtest.MinSec(5, 29)},
		{"Glory Box", "Portishead", designtest.MinSec(5, 1)},
		{"Hyperballad", "Björk", designtest.MinSec(5, 21)},
		{"Roads", "Portishead", designtest.MinSec(5, 5)},
		{"Black Steel", "Tricky", designtest.MinSec(5, 39)},
		{"Dissolved Girl", "Massive Attack", designtest.MinSec(6, 5)},
		{"Man Next Door", "Massive Attack", designtest.MinSec(5, 55)},
		{"Midnight in a Perfect World", "DJ Shadow", designtest.MinSec(4, 58)},
		{"Kelly Watch the Stars", "Air", designtest.MinSec(3, 44)},
		{"Svefn-g-englar", "Sigur Rós", designtest.MinSec(10, 4)},
		{"Archangel", "Burial", designtest.MinSec(3, 58)},
		{"Kiara", "Bonobo", designtest.MinSec(3, 51)},
		{"Avril 14th", "Aphex Twin", designtest.MinSec(2, 5)},
		{"Roygbiv", "Boards of Canada", designtest.MinSec(2, 31)},
		{"Breathe Me", "Sia", designtest.MinSec(4, 31)},
	}

	videos := make([]sources.Track, 0, boardLikedVideos)

	for i := range boardLikedVideos {
		each := shown[i%len(shown)]
		ref := fmt.Sprintf("v%010d", i)

		videos = append(videos, sources.Track{
			Source: boardYouTubeKey, Ref: ref, Title: each.title, Artist: each.channel, AlbumRef: ref,
			Duration: each.length,
		})
	}

	return videos
}

// youtubeBoardPlayback returns the history state played from Liked Music on YouTube: every entry
// comes from the boards' YouTube source and names Liked Music as where it was queued from, as
// playlistQueue queues it, and the current entry, Dissolved Girl, is Liked Music's sixth video.
func youtubeBoardPlayback() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = boardYouTubeKey
		st.Queue[i].Item.From = playback.Origin{Source: boardYouTubeKey, Ref: boardLikedRef}

		if st.Queue[i].ID == st.Current {
			st.Queue[i].Item.Ref = likedVideos()[boardPlayingVideo].Ref
		}
	}

	return st
}

// youtubeSearchState returns the search the YouTube search board shows for "teardrop": Local
// answered in 18 ms with Mezzanine's Teardrop, Jellyfin is still searching, Navidrome timed out,
// Plex is out of search, and YouTube answered in 2.8 s with ten videos and ten playlists. The
// panel is rows lines tall inside.
func youtubeSearchState(t *testing.T, rows int) *searchState {
	t.Helper()

	members := append(idleMembers(t), search.Participant{
		Searcher: &fakeSearcher{reply: answerWith(0, sources.Results{}, nil)}, Key: boardYouTubeKey,
		Name: youtubeDisplay, InSearch: true,
	})

	s := newSearchState(t.Context(), members)
	s.resize(rows)
	require.NotNil(t, s.setQuery("teardrop"))
	require.Len(t, s.tick(searchTickMsg{gen: s.gen}), 4)

	teardrop := sources.Results{Tracks: []sources.Track{{
		Source: sources.LocalKey, Ref: "/music/teardrop.flac", Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
		Duration: designtest.MinSec(5, 29),
	}}}

	for _, msg := range []searchAnswerMsg{
		{key: sources.LocalKey, answer: search.Answer{Results: teardrop, Took: 18 * time.Millisecond}, gen: s.gen},
		{key: "navidrome:1", answer: search.Answer{Err: search.ErrTimedOut, Took: 5 * time.Second}, gen: s.gen},
		{key: boardYouTubeKey, answer: search.Answer{Results: youtubeResults(), Took: 2800 * time.Millisecond}, gen: s.gen},
	} {
		s.answer(&msg)
	}

	return s
}

// youtubeResults returns what YouTube finds for "teardrop" on the search board: ten videos, by
// their channels, and ten playlists, of which the board shows the first five.
func youtubeResults() sources.Results {
	// videos lists the videos in YouTube's order.
	videos := []struct {
		title, channel string
		length         time.Duration
	}{
		{"Massive Attack - Teardrop", "Massive Attack", designtest.MinSec(5, 31)},
		{"Teardrop", "Massive Attack - Topic", designtest.MinSec(5, 30)},
		{"José González - Teardrop", "José González", designtest.MinSec(3, 21)},
		{"Newton Faulkner - Teardrop", "Newton Faulkner", designtest.MinSec(4, 12)},
		{"Teardrop (Scream Team Remix)", "Massive Attack - Topic", designtest.MinSec(7, 23)},
		{"Taylor Swift - Teardrops On My Guitar", "Taylor Swift", designtest.MinSec(3, 35)},
		{"Womack & Womack - Teardrops", "Womack & Womack", designtest.MinSec(4, 46)},
		{"The Teardrop Explodes - Reward", "The Teardrop Explodes", designtest.MinSec(2, 42)},
		{"Massive Attack - Teardrop (Lyrics)", "Lyrics Vault", designtest.MinSec(5, 30)},
		{"Teardrop (Piano Cover)", "Keys & Covers", designtest.MinSec(4, 58)},
	}

	// playlists lists the playlists in YouTube's order, with their video counts.
	playlists := []struct {
		title, owner string
		videos       int
	}{
		{"Massive Attack - Mezzanine", "Massive Attack", 11},
		{"Teardrop (Remixes)", "Massive Attack", 6},
		{"Songs Like Teardrop", "Chill Nation", 50},
		{"Teardrop Covers", "Covers Collective", 24},
		{"Trip Hop Classics", "Trip Hop Nation", 120},
		{"Trip Hop Essentials", "Chill Nation", 80},
		{"90s Trip Hop", "Trip Hop Nation", 64},
		{"Massive Attack Live", "Massive Attack", 18},
		{"Teardrop Acoustic", "Covers Collective", 12},
		{"Bristol Sound", "Trip Hop Nation", 45},
	}

	found := sources.Results{}

	for i, each := range videos {
		ref := fmt.Sprintf("vsearch%04d", i)

		found.Tracks = append(found.Tracks, sources.Track{
			Source: boardYouTubeKey, Ref: ref, Title: each.title, Artist: each.channel, AlbumRef: ref,
			Duration: each.length,
		})
	}

	for i, each := range playlists {
		found.Playlists = append(found.Playlists, sources.Playlist{
			Source: boardYouTubeKey, Ref: fmt.Sprintf("PLsearch%02d", i), Title: each.title, Owner: each.owner,
			Count: each.videos,
		})
	}

	return found
}

// hms returns the duration of h hours, m minutes and s seconds.
func hms(h, m, s int) time.Duration {
	return time.Duration(h)*time.Hour + designtest.MinSec(m, s)
}
