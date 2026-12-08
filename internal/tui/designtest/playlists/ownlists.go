// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	librarytest "github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// The sample data of the boards of gofi's own lists.
const (
	// LateNightID is the ID of the gofi playlist the boards open, Late Night.
	//
	// The user made it last of the four the boards list, so it comes first, the newest.
	LateNightID = 4
	// LateNightTracks is how many entries Late Night holds.
	LateNightTracks = 27
	// OwnCursor is the row of gofi's own lists the boards' cursor is on: Late Night.
	OwnCursor = 2
	// OwnRows is how many of gofi's own lists the boards list: the two built in and four of the
	// user's.
	OwnRows = 6
	// GoneServerKey is the key of the removed server some of the boards' rows came from.
	GoneServerKey = "subsonic:9"
)

// OwnPlaylistRows returns the rows of gofi's own lists the gofi board lists.
//
// Favorites counts 128 tracks and Recently played counts 1,204 plays. The user's four playlists
// follow them, the newest first, as gofi lists them unless told otherwise. The user made Bristol
// Sound first and Late Night last.
//
// Returns:
//   - []catalog.Playlist: the rows.
//
//nolint:mnd // The counts, IDs and lengths are the boards' data.
func OwnPlaylistRows() []catalog.Playlist {
	rows := make([]catalog.Playlist, 0, OwnRows)

	rows = append(rows,
		catalog.Playlist{
			Source: source.PlaylistsKey, Ref: library.FavoritesRef, Title: "Favorites", Owner: library.Owner,
			Count: favoriteTracks, Duration: favoritesLength,
			Smart: false, ReadOnly: false,
		},
		catalog.Playlist{
			Source: source.PlaylistsKey, Ref: library.RecentRef, Title: "Recently played", Owner: library.Owner,
			Count: PlayCount, Duration: 0,
			Smart: false, ReadOnly: false,
		},
	)

	// The user's playlists, with their counts and lengths.
	mine := []struct {
		title  string
		length time.Duration
		tracks int
		id     int64
	}{
		{"Late Night", HMS(1, 52, 40), LateNightTracks, LateNightID},
		{"Road Trip 2026", HMS(5, 56, 2), 88, 3},
		{"Sunday Morning", HMS(2, 21, 9), 35, 2},
		{"Bristol Sound", HMS(2, 24, 55), 31, 1},
	}

	for _, each := range mine {
		rows = append(rows, catalog.Playlist{
			Source: source.PlaylistsKey, Ref: library.Ref(each.id), Title: each.title, Owner: library.Owner,
			Count: each.tracks, Duration: each.length,
			Smart: false, ReadOnly: false,
		})
	}

	return rows
}

// LateNightEntries returns Late Night's 27 entries as its boards show them. The first 15 are the
// board's. Glory Box's server is gone. Dissolved Girl, the third, is the video the boards play.
//
// Returns:
//   - []playlists.Entry: the entries, in playlist order.
//
//nolint:mnd // The counts, IDs and lengths are the boards' data.
func LateNightEntries() []playlists.Entry {
	// shown lists the entries the board shows, with their sources.
	shown := []struct {
		title, artist, source string
		length                time.Duration
	}{
		{boardTeardrop, designtest.BoardArtist, accounts.YouTubeKey, designtest.MinSec(5, 29)},
		{"Roads", designtest.BoardPortishead, designtest.ServerKey, designtest.MinSec(5, 5)},
		{boardDissolvedGirl, designtest.BoardArtist, accounts.YouTubeKey, designtest.MinSec(6, 5)},
		{boardPinkMoon, "Nick Drake", source.LocalKey, designtest.MinSec(2, 4)},
		{boardGloryBox, designtest.BoardPortishead, GoneServerKey, designtest.MinSec(5, 6)},
		{"Kiara", "Bonobo", accounts.YouTubeKey, designtest.MinSec(3, 51)},
		{"Black Steel", "Tricky", accounts.YouTubeKey, designtest.MinSec(5, 39)},
		{"Hyperballad", librarytest.BoardBjork, accounts.YouTubeKey, designtest.MinSec(5, 21)},
		{"Unfinished Sympathy", designtest.BoardArtist, source.LocalKey, designtest.MinSec(5, 8)},
		{"Archangel", boardBurial, designtest.ServerKey, designtest.MinSec(3, 58)},
		{"Avril 14th", boardAphexTwin, accounts.YouTubeKey, designtest.MinSec(2, 5)},
		{boardRoygbiv, librarytest.SearchArtist, source.LocalKey, designtest.MinSec(2, 31)},
		{"So What", "Miles Davis", source.LocalKey, designtest.MinSec(9, 22)},
		//nolint:misspell // The song's title.
		{"Cherry-coloured Funk", boardCocteauTwins, source.LocalKey, designtest.MinSec(3, 12)},
		{"Breathe Me", "Sia", accounts.YouTubeKey, designtest.MinSec(4, 31)},
	}

	entries := make([]playlists.Entry, 0, LateNightTracks)

	for i := range LateNightTracks {
		each := shown[i%len(shown)]
		item := queue.Item{
			Source: each.source, Ref: fmt.Sprintf("late-%02d", i), Title: each.title, Artist: each.artist,
			ArtistRef: "", Album: "",
			AlbumRef: "", Genre: "", From: playlists.Origin(LateNightID), Format: audio.Format{}, Gain: audio.Gain{},
			Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: each.length,
		}

		if i == 2 {
			item.Ref = LikedTracks()[PlayingVideo].Ref
		}

		found := availability.Available
		if item.Source == GoneServerKey {
			found = availability.SourceGone
		}

		entries = append(entries, playlists.Entry{Added: time.Time{}, Item: item, Position: i, Availability: found})
	}

	return entries
}

// LateNightPlayback returns the history state played from Late Night on YouTube: the YouTube
// boards' state with every entry naming Late Night as where it was queued from.
//
// Returns:
//   - playback.State: the state.
func LateNightPlayback() playback.State {
	st := YouTubePlayback()

	for i := range st.Queue {
		st.Queue[i].Item.From = playlists.Origin(LateNightID)
	}

	return st
}
