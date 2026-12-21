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

// Names the boards of the Playlists view, Favorites, and Recently played show.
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
	// boardAphexTwin names tracks and an artist on the boards.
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
	// RoadTripCount is how many tracks Road Trip 2026 holds, a Navidrome playlist "sarah" owns.
	RoadTripCount = 88
	// TripHopCount is how many tracks Trip Hop Essentials holds, a Navidrome playlist the board's
	// user owns.
	TripHopCount = 42
	// tripHopRef is the Ref of Trip Hop Essentials, the Navidrome playlist the board plays from.
	tripHopRef = "pl-trip-hop"
	// roadTripRef is the Ref of Road Trip 2026, the fifth of the server's playlists.
	roadTripRef = "pl-04"
	// starredJazz is a smart playlist of the media servers' boards.
	starredJazz = "Starred Jazz"
	// warpClassics is a playlist of the media servers' boards that Plex fills by rules.
	warpClassics = "Warp Classics"
)

// HMS returns the duration of h hours, m minutes, and s seconds.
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
// order. Liked Music comes first, and then the account's other playlists and the ones it saved.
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

// LikedTracks returns Liked Music's 412 videos. The first 15 are the ones the playlist board shows,
// by their channels, and then more of the same follow.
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
// order, owned by "nick" and "sarah".
//
// The board's user cannot change the playlists "sarah" owns. Nor can they change Starred Jazz, a smart
// playlist, which Navidrome reports read-only.
//
// Returns:
//   - []catalog.Playlist: the playlists.
func ServerPlaylistRows() []catalog.Playlist {
	rows := playlistRows(designtest.ServerKey, "pl-%02d", tripHopRef, serverListing())

	for i := range rows {
		rows[i].ReadOnly = rows[i].Owner != settings.BoardUser || rows[i].Title == starredJazz
	}

	return rows
}

// PlexPlaylistRows returns the 11 playlists the Plex Playlists board lists, the Navidrome board's
// on a Plex server.
//
// Plex names no owners, and Warp Classics and Starred Jazz are smart playlists.
//
// Parameters:
//   - key: the key of the board's Plex source.
//
// Returns:
//   - []catalog.Playlist: the playlists.
func PlexPlaylistRows(key string) []catalog.Playlist {
	rows := playlistRows(key, "pl-%02d", tripHopRef, serverListing())

	for i := range rows {
		rows[i].Owner = ""
		rows[i].Smart = rows[i].Title == warpClassics || rows[i].Title == starredJazz
	}

	return rows
}

// RoadTripTracks returns the tracks of Road Trip 2026 on Navidrome, which are the first 88 of Liked
// Music's videos as the server's tracks.
//
// Returns:
//   - []catalog.Track: the tracks, in playlist order.
func RoadTripTracks() []catalog.Track {
	return serverTracks(RoadTripCount)
}

// TripHopTracks returns the tracks of Trip Hop Essentials on Navidrome, which are the first 42 of
// Liked Music's videos as the server's tracks.
//
// Returns:
//   - []catalog.Track: the tracks, in playlist order.
func TripHopTracks() []catalog.Track {
	return serverTracks(TripHopCount)
}

// ServerPlaylistTracks returns the tracks of the Navidrome playlists the boards open by Ref. The
// playlists are Road Trip 2026 and Trip Hop Essentials.
//
// Returns:
//   - map[string][]catalog.Track: the tracks.
func ServerPlaylistTracks() map[string][]catalog.Track {
	return map[string][]catalog.Track{roadTripRef: RoadTripTracks(), tripHopRef: TripHopTracks()}
}

// TripHopPlayback returns the history state played from Trip Hop Essentials on a media server.
// Every entry comes from the server and has the playlist as where it was queued from.
//
// Parameters:
//   - key: the key of the server's source.
//
// Returns:
//   - playback.State: the state.
func TripHopPlayback(key string) playback.State {
	st := designtest.ServerState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = key
		st.Queue[i].Item.From = catalog.Origin{Source: key, Ref: tripHopRef}
	}

	return st
}

// RoadTripPlayback returns the history state played from Road Trip 2026 on Navidrome. Every
// entry comes from the server and has the playlist as where it was queued from. The current
// entry, Dissolved Girl, is the playlist's sixth track.
//
// Returns:
//   - playback.State: the state.
func RoadTripPlayback() playback.State {
	return serverListPlayback(roadTripRef)
}

// TripHopListPlayback returns the history state played from Trip Hop Essentials on Navidrome. The
// current entry, Dissolved Girl, is the playlist's sixth track.
//
// Returns:
//   - playback.State: the state.
func TripHopListPlayback() playback.State {
	return serverListPlayback(tripHopRef)
}

// serverListing returns the playlists the media servers' Playlists boards list, in the server's
// order, with their owners, lengths, and counts.
//
// Returns:
//   - []boardPlaylist: the playlists.
//
//nolint:mnd // The counts and lengths are the boards' data.
func serverListing() []boardPlaylist {
	return []boardPlaylist{
		{"Trip Hop Essentials", settings.BoardUser, HMS(3, 18, 27), 42},
		{"Late Night", settings.BoardUser, HMS(1, 52, 40), 27},
		{"Sunday Morning", "sarah", HMS(2, 21, 9), 35},
		{"Focus", settings.BoardUser, HMS(4, 47, 13), 64},
		{"Road Trip 2026", "sarah", HMS(5, 56, 2), 88},
		{"Bristol Sound", settings.BoardUser, HMS(2, 24, 55), 31},
		{"Kitchen Disco", "sarah", HMS(3, 12, 44), 50},
		{warpClassics, settings.BoardUser, HMS(3, 41, 30), 46},
		{"Rainy Day", settings.BoardUser, HMS(1, 38, 16), 23},
		{"Running", "sarah", HMS(2, 31, 58), 40},
		{starredJazz, settings.BoardUser, HMS(2, 9, 47), 19},
	}
}

// playlistRows returns a board's playlists as a source lists them, each ref but the first's
// numbered by its row.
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

// serverTracks returns the first of Liked Music's videos, as the Navidrome server's tracks.
//
// Parameters:
//   - count: how many.
//
// Returns:
//   - []catalog.Track: the tracks.
func serverTracks(count int) []catalog.Track {
	tracks := LikedTracks()[:count]

	for i := range tracks {
		tracks[i].Source = designtest.ServerKey
	}

	return tracks
}

// serverListPlayback returns the history state played from a Navidrome playlist that opens with
// Liked Music's videos. Every entry comes from the server and has the playlist as where it was
// queued from. The current entry, Dissolved Girl, is the playlist's sixth track.
//
// Parameters:
//   - ref: the playlist's Ref.
//
// Returns:
//   - playback.State: the state.
func serverListPlayback(ref string) playback.State {
	st := designtest.ServerState()

	for i := range st.Queue {
		st.Queue[i].Item.From = catalog.Origin{Source: designtest.ServerKey, Ref: ref}

		if st.Queue[i].ID == st.Current {
			st.Queue[i].Item.Ref = RoadTripTracks()[PlayingVideo].Ref
		}
	}

	return st
}
