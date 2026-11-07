// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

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
	// TripHopRef is the Ref of Trip Hop Essentials, the Navidrome playlist the board plays from.
	TripHopRef = "pl-trip-hop"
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
	return time.Duration(h)*time.Hour + MinSec(m, s)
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
	listed := []struct {
		title, owner string
		length       time.Duration
		videos       int
	}{
		{"Liked Music", BoardUser, HMS(27, 48, 10), LikedVideos},
		{"Liked Videos", BoardUser, HMS(96, 14, 37), 1287},
		{"Late Night Trip Hop", BoardUser, HMS(3, 21, 40), 48},
		{"KEXP Live Performances", "KEXP", HMS(98, 41, 12), 268},
		{"Boiler Room: Ambient", "Boiler Room", HMS(41, 52, 8), 34},
		{"Warp Records Essentials", "Warp Records", HMS(4, 6, 31), 52},
		{"COLORS SHOW", "COLORS", HMS(5, 38, 22), 96},
		{"Blue Note Classics", "Blue Note Records", HMS(6, 2, 47), 75},
		{"Solid Steel Radio Shows", "Ninja Tune", HMS(17, 44, 9), 18},
		{"Running", BoardUser, HMS(1, 58, 44), 31},
		{"Sunday Morning Jazz", BoardUser, HMS(2, 14, 5), 26},
		{"Chillhop Essentials Summer 2026", "Chillhop Music", HMS(1, 42, 18), 40},
		{"Ambient Works", BoardUser, HMS(3, 48, 51), 22},
		{"Tiny Desk Concerts", "NPR Music", HMS(51, 9, 37), 186},
	}

	rows := make([]catalog.Playlist, 0, len(listed))

	for i, each := range listed {
		ref := fmt.Sprintf("PLboard%02d", i)
		if i == 0 {
			ref = LikedRef
		}

		rows = append(rows, catalog.Playlist{
			Source: YouTubeKey, Ref: ref, Title: each.title, Owner: each.owner, Count: each.videos,
			Duration: each.length,
		})
	}

	return rows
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
		{boardTeardrop, boardArtist, MinSec(5, 29)},
		{boardGloryBox, boardPortishead, MinSec(5, 1)},
		{"Hyperballad", boardBjork, MinSec(5, 21)},
		{"Roads", boardPortishead, MinSec(5, 5)},
		{"Black Steel", "Tricky", MinSec(5, 39)},
		{boardDissolvedGirl, boardArtist, MinSec(6, 5)},
		{"Man Next Door", boardArtist, MinSec(5, 55)},
		{"Midnight in a Perfect World", boardDJShadow, MinSec(4, 58)},
		{"Kelly Watch the Stars", "Air", MinSec(3, 44)},
		{"Svefn-g-englar", boardSigurRos, MinSec(10, 4)},
		{"Archangel", boardBurial, MinSec(3, 58)},
		{"Kiara", "Bonobo", MinSec(3, 51)},
		{"Avril 14th", boardAphexTwin, MinSec(2, 5)},
		{boardRoygbiv, SearchArtist, MinSec(2, 31)},
		{"Breathe Me", "Sia", MinSec(4, 31)},
	}

	videos := make([]catalog.Track, 0, LikedVideos)

	for i := range LikedVideos {
		each := shown[i%len(shown)]
		ref := fmt.Sprintf("v%010d", i)

		videos = append(videos, catalog.Track{
			Source: YouTubeKey, Ref: ref, Title: each.title, Artist: each.channel, Album: "", AlbumRef: ref, Genre: "",
			Format: audio.Format{}, Gain: audio.Gain{}, Year: 0, Disc: 0, Number: 0, Duration: each.length,
		})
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
	st := HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = YouTubeKey
		st.Queue[i].Item.From = catalog.Origin{Source: YouTubeKey, Ref: LikedRef}

		if st.Queue[i].ID == st.Current {
			st.Queue[i].Item.Ref = LikedTracks()[PlayingVideo].Ref
		}
	}

	return st
}

// ServerPlaylistRows returns the 11 playlists the Navidrome Playlists board lists in the server's
// order. They are nick's and sarah's.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//
//nolint:mnd // The counts and lengths are the boards' data.
func ServerPlaylistRows() []catalog.Playlist {
	// listed lists the board's rows with their track counts and lengths.
	listed := []struct {
		title, owner string
		length       time.Duration
		tracks       int
	}{
		{"Trip Hop Essentials", BoardUser, HMS(3, 18, 27), 42},
		{"Late Night", BoardUser, HMS(1, 52, 40), 27},
		{"Sunday Morning", "sarah", HMS(2, 21, 9), 35},
		{"Focus", BoardUser, HMS(4, 47, 13), 64},
		{"Road Trip 2026", "sarah", HMS(5, 56, 2), 88},
		{"Bristol Sound", BoardUser, HMS(2, 24, 55), 31},
		{"Kitchen Disco", "sarah", HMS(3, 12, 44), 50},
		{"Warp Classics", BoardUser, HMS(3, 41, 30), 46},
		{"Rainy Day", BoardUser, HMS(1, 38, 16), 23},
		{"Running", "sarah", HMS(2, 31, 58), 40},
		{"Starred Jazz", BoardUser, HMS(2, 9, 47), 19},
	}

	rows := make([]catalog.Playlist, 0, len(listed))

	for i, each := range listed {
		ref := fmt.Sprintf("pl-%02d", i)
		if i == 0 {
			ref = TripHopRef
		}

		rows = append(rows, catalog.Playlist{
			Source: ServerKey, Ref: ref, Title: each.title, Owner: each.owner, Count: each.tracks,
			Duration: each.length,
		})
	}

	return rows
}

// ServerPlaylistPlayback returns the history state played from Trip Hop Essentials on Navidrome:
// every entry comes from the server and names the playlist as where it was queued from.
//
// Returns:
//   - playback.State: the state.
func ServerPlaylistPlayback() playback.State {
	st := ServerState()

	for i := range st.Queue {
		st.Queue[i].Item.From = catalog.Origin{Source: ServerKey, Ref: TripHopRef}
	}

	return st
}
