// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
)

// boardPlaylist is a playlist a board lists, with how many items it holds and how long they play.
type boardPlaylist struct {
	// title is the playlist's title.
	title string
	// owner is who keeps the playlist.
	owner string
	// length is how long its items play.
	length time.Duration
	// count is how many items it holds.
	count int
}

// Names the boards of the Playlists view, Favorites and Recently played show.
const (
	// boardTeardrop is Massive Attack's Teardrop.
	boardTeardrop = "Teardrop"
	// boardGloryBox is Portishead's Glory Box.
	boardGloryBox = "Glory Box"
	// boardDissolvedGirl is Massive Attack's Dissolved Girl, which the boards play.
	boardDissolvedGirl = "Dissolved Girl"
	// boardRoygbiv is Boards of Canada's Roygbiv.
	boardRoygbiv = "Roygbiv"
	// boardPinkMoon is Nick Drake's Pink Moon.
	boardPinkMoon = "Pink Moon"
	// boardSigurRos is Sigur Rós.
	boardSigurRos = "Sigur Rós"
	// boardAphexTwin is Aphex Twin.
	boardAphexTwin = "Aphex Twin"
	// boardBurial is Burial.
	boardBurial = "Burial"
	// boardCocteauTwins is Cocteau Twins.
	boardCocteauTwins = "Cocteau Twins"
	// boardDJShadow is DJ Shadow.
	boardDJShadow = "DJ Shadow"
	// boardGrooveSalad is SomaFM's Groove Salad.
	boardGrooveSalad = "SomaFM · Groove Salad"
)

// The playlists of the Playlists boards of YouTube and Navidrome.
const (
	// LikedRef is the Ref of Liked Music, the YouTube playlist the boards play from.
	LikedRef = "LM"
	// LikedVideos is how many videos Liked Music holds.
	LikedVideos = 412
	// PlayingVideo is the index of Dissolved Girl, which the boards play, among Liked Music's
	// videos.
	PlayingVideo = 5
	// ServerPlaylists is how many playlists the boards' Navidrome server lists.
	ServerPlaylists = 11
	// tripHopRef is the Ref of Trip Hop Essentials, the Navidrome playlist the board plays from.
	tripHopRef = "pl-trip-hop"
)

// HMS returns the duration of h hours, m minutes and s seconds.
//
// Parameters:
//   - h: the hours.
//   - m: the minutes.
//   - s: the seconds.
//
// Returns:
//   - [time.Duration]: the duration.
func HMS(h, m, s int) time.Duration {
	return time.Duration(h)*time.Hour + designtest.MinSec(m, s)
}

// YouTubePlaylistRows returns the 14 playlists the YouTube Playlists board lists, in the account's
// order: Liked Music first, then the account's other playlists and the ones it saved.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//
//nolint:mnd // The counts and lengths are the boards' data.
func YouTubePlaylistRows() []catalog.Playlist {
	// listed lists the board's rows with their video counts and lengths.
	listed := []boardPlaylist{
		{"Liked Music", settings.BoardUser, HMS(27, 48, 10), LikedVideos},
		{"Liked Videos", settings.BoardUser, HMS(96, 14, 37), 1287},
		{"Late Night Trip Hop", settings.BoardUser, HMS(3, 21, 40), 48},
		{"KEXP Live Performances", "KEXP", HMS(98, 41, 12), 268},
		{"Boiler Room: Ambient", "Boiler Room", HMS(41, 52, 8), 34},
		{"Warp Records Essentials", "Warp Records", HMS(4, 6, 31), 52},
		{"COLORS SHOW", "COLORS", HMS(5, 38, 22), 96},
		{"Blue Note Classics", "Blue Note Records", HMS(6, 2, 47), 75},
		{"Solid Steel Radio Shows", "Ninja Tune", HMS(17, 44, 9), 18},
		{"Running", settings.BoardUser, HMS(1, 58, 44), 31},
		{"Sunday Morning Jazz", settings.BoardUser, HMS(2, 14, 5), 26},
		{"Chillhop Essentials Summer 2026", "Chillhop Music", HMS(1, 42, 18), 40},
		{"Ambient Works", settings.BoardUser, HMS(3, 48, 51), 22},
		{"Tiny Desk Concerts", "NPR Music", HMS(51, 9, 37), 186},
	}

	return playlistRows(accounts.YouTubeKey, "PLboard%02d", LikedRef, listed)
}

// LikedTracks returns Liked Music's 412 videos. The first are the 15 the playlist board shows, by
// their channels. More of the same fill the rest of the playlist.
//
// Returns:
//   - []catalog.Track: the videos, in playlist order.
//
//nolint:mnd // The counts and lengths are the boards' data.
func LikedTracks() []catalog.Track {
	// shown lists the videos the board shows, in playlist order.
	shown := []struct {
		title, channel string
		length         time.Duration
	}{
		{boardTeardrop, designtest.BoardArtist, designtest.MinSec(5, 29)},
		{boardGloryBox, designtest.BoardPortishead, designtest.MinSec(5, 1)},
		{"Hyperballad", library.BoardBjork, designtest.MinSec(5, 21)},
		{"Roads", designtest.BoardPortishead, designtest.MinSec(5, 5)},
		{"Black Steel", "Tricky", designtest.MinSec(5, 39)},
		{boardDissolvedGirl, designtest.BoardArtist, designtest.MinSec(6, 5)},
		{"Man Next Door", designtest.BoardArtist, designtest.MinSec(5, 55)},
		{"Midnight in a Perfect World", boardDJShadow, designtest.MinSec(4, 58)},
		{"Kelly Watch the Stars", "Air", designtest.MinSec(3, 44)},
		{"Svefn-g-englar", boardSigurRos, designtest.MinSec(10, 4)},
		{"Archangel", boardBurial, designtest.MinSec(3, 58)},
		{"Kiara", "Bonobo", designtest.MinSec(3, 51)},
		{"Avril 14th", boardAphexTwin, designtest.MinSec(2, 5)},
		{boardRoygbiv, library.SearchArtist, designtest.MinSec(2, 31)},
		{"Breathe Me", "Sia", designtest.MinSec(4, 31)},
	}

	videos := make([]catalog.Track, 0, LikedVideos)

	for i := range LikedVideos {
		each := shown[i%len(shown)]
		ref := fmt.Sprintf("v%010d", i)

		videos = append(videos, library.YouTubeVideo(ref, each.title, each.channel, each.length))
	}

	return videos
}

// YouTubePlayback returns the history state played from Liked Music on YouTube. Every entry comes
// from the boards' YouTube source and names Liked Music as where it was queued from. The current
// entry, Dissolved Girl, is Liked Music's sixth video.
//
// Returns:
//   - playback.State: the state.
func YouTubePlayback() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = accounts.YouTubeKey
		st.Queue[i].Item.From = catalog.Origin{Source: accounts.YouTubeKey, Ref: LikedRef}

		if st.Queue[i].ID == st.Current {
			st.Queue[i].Item.Ref = LikedTracks()[PlayingVideo].Ref
		}
	}

	return st
}

// ServerPlaylistRows returns the 11 playlists the Navidrome Playlists board lists in the server's
// order. Their owners are "nick" and "sarah".
//
// Returns:
//   - []catalog.Playlist: the playlists.
//
//nolint:mnd // The counts and lengths are the boards' data.
func ServerPlaylistRows() []catalog.Playlist {
	// listed lists the board's rows with their track counts and lengths.
	listed := []boardPlaylist{
		{"Trip Hop Essentials", settings.BoardUser, HMS(3, 18, 27), 42},
		{"Late Night", settings.BoardUser, HMS(1, 52, 40), 27},
		{"Sunday Morning", "sarah", HMS(2, 21, 9), 35},
		{"Focus", settings.BoardUser, HMS(4, 47, 13), 64},
		{"Road Trip 2026", "sarah", HMS(5, 56, 2), 88},
		{"Bristol Sound", settings.BoardUser, HMS(2, 24, 55), 31},
		{"Kitchen Disco", "sarah", HMS(3, 12, 44), 50},
		{"Warp Classics", settings.BoardUser, HMS(3, 41, 30), 46},
		{"Rainy Day", settings.BoardUser, HMS(1, 38, 16), 23},
		{"Running", "sarah", HMS(2, 31, 58), 40},
		{"Starred Jazz", settings.BoardUser, HMS(2, 9, 47), 19},
	}

	return playlistRows(designtest.ServerKey, "pl-%02d", tripHopRef, listed)
}

// ServerPlaylistPlayback returns the history state played from Trip Hop Essentials on Navidrome.
// Every entry comes from the server and has the playlist as where it was queued from.
//
// Returns:
//   - playback.State: the state.
func ServerPlaylistPlayback() playback.State {
	st := designtest.ServerState()

	for i := range st.Queue {
		st.Queue[i].Item.From = catalog.Origin{Source: designtest.ServerKey, Ref: tripHopRef}
	}

	return st
}

// playlistRows returns a board's playlists as a source lists them, each ref numbered by its row
// but the first's.
//
// Parameters:
//   - src: the key of the source that keeps them.
//   - refFormat: formats a row's number as its playlist's ref, such as "pl-%02d".
//   - first: the first playlist's ref.
//   - listed: the playlists, in the board's order.
//
// Returns:
//   - []catalog.Playlist: the playlists.
func playlistRows(src, refFormat, first string, listed []boardPlaylist) []catalog.Playlist {
	rows := make([]catalog.Playlist, 0, len(listed))

	for i, each := range listed {
		ref := fmt.Sprintf(refFormat, i)
		if i == 0 {
			ref = first
		}

		rows = append(rows, catalog.Playlist{
			Source: src, Ref: ref, Title: each.title, Owner: each.owner, Count: each.count, Duration: each.length,
			Smart: false, ReadOnly: false,
		})
	}

	return rows
}
