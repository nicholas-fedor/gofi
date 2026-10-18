// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// boardFavorite is one favorite the Favorites board shows.
type boardFavorite struct {
	// title is its title or name.
	title string
	// artist is its artist, or "".
	artist string
	// source is the key of its source.
	source string
	// length is its length, or 0.
	length time.Duration
	// kind is what it is.
	kind favorites.Kind
	// found tells whether it can still play.
	found playlists.Availability
}

// boardPlay is one play the Recently played board shows.
type boardPlay struct {
	// title is the track's title, or what the station's stream said was on air.
	title string
	// artist is the track's artist, or the station's name.
	artist string
	// source is the key of its source.
	source string
	// age is how long before RecentNow the play started.
	age time.Duration
	// found tells whether it can still play.
	found playlists.Availability
}

// PlayCount is how many plays the Recently played board lists.
const PlayCount = 1204

// RecentNow returns the time the Recently played board's plays count from: the evening of
// Tuesday 13 October 2026.
//
// Returns:
//   - [time.Time]: the time.
func RecentNow() time.Time {
	return time.Date(2026, time.October, 13, 20, 0, 0, 0, time.UTC)
}

// BoardFavorites returns the favorites the Favorites board lists: 148, newest first, of which 128
// tracks, 12 albums, 5 artists and 3 stations, the first 15 the board's, with Teardrop's source
// gone, Svefn-g-englar's file missing, and Dissolved Girl the video the boards play.
//
// Returns:
//   - []favorites.Favorite: the favorites.
//
//nolint:mnd // The counts, ages and lengths are the boards' data.
func BoardFavorites() []favorites.Favorite {
	shown := []boardFavorite{
		{"Reckoner", boardRadiohead, sources.LocalKey, MinSec(4, 50), favorites.KindTrack, playlists.Available},
		{"In Rainbows", boardRadiohead, sources.LocalKey, MinSec(42, 39), favorites.KindAlbum, playlists.Available},
		{boardDissolvedGirl, boardArtist, YouTubeKey, MinSec(6, 5), favorites.KindTrack, playlists.Available},
		{boardGrooveSalad, "", sources.RadioKey, 0, favorites.KindStation, playlists.Available},
		{boardArtist, "", ServerKey, 0, favorites.KindArtist, playlists.Available},
		{boardTeardrop, boardArtist, GoneServerKey, MinSec(5, 29), favorites.KindTrack, playlists.SourceGone},
		{"Mezzanine", boardArtist, ServerKey, MinSec(63, 23), favorites.KindAlbum, playlists.Available},
		{"Hyperballad", boardBjork, YouTubeKey, MinSec(5, 21), favorites.KindTrack, playlists.Available},
		{SearchArtist, "", sources.LocalKey, 0, favorites.KindArtist, playlists.Available},
		{boardGloryBox, boardPortishead, ServerKey, MinSec(5, 6), favorites.KindTrack, playlists.Available},
		{
			"Selected Ambient Works 85–92", boardAphexTwin, sources.LocalKey, MinSec(74, 26), favorites.KindAlbum,
			playlists.Available,
		},
		{boardRoygbiv, SearchArtist, sources.LocalKey, MinSec(2, 31), favorites.KindTrack, playlists.Available},
		{"NTS Radio 1", "", sources.RadioKey, 0, favorites.KindStation, playlists.Available},
		{"Unfinished Sympathy", boardArtist, sources.LocalKey, MinSec(5, 8), favorites.KindTrack, playlists.Available},
		{"Svefn-g-englar", boardSigurRos, sources.LocalKey, MinSec(10, 4), favorites.KindTrack, playlists.Missing},
	}

	// rest counts the favorites of each kind after the board's, to the board's totals.
	rest := []struct {
		kind  favorites.Kind
		count int
	}{{favorites.KindTrack, 120}, {favorites.KindAlbum, 9}, {favorites.KindArtist, 3}, {favorites.KindStation, 1}}

	for _, each := range rest {
		for i := range each.count {
			title := fmt.Sprintf("%s %d", each.kind, i)

			shown = append(shown, boardFavorite{
				title, "Artist", sources.LocalKey, MinSec(3, 0), each.kind, playlists.Available,
			})
		}
	}

	favs := make([]favorites.Favorite, 0, len(shown))

	for i, each := range shown {
		fav := favorites.Favorite{
			Added: time.Time{}, StationAdded: time.Time{}, Source: each.source, Ref: fmt.Sprintf("fav-%03d", i),
			Title: each.title, Artist: each.artist, Album: "", AlbumRef: "", Year: 0, Duration: each.length,
			Kind: each.kind, Availability: each.found,
		}

		if each.title == boardDissolvedGirl {
			fav.Ref = LikedTracks()[PlayingVideo].Ref
		}

		favs = append(favs, fav)
	}

	return favs
}

// BoardPlays returns the plays the Recently played board lists: 1,204, newest first, the first 15
// the board's, the newest Dissolved Girl, which plays, the plays of two stations by what their
// streams said was on air, and an older Teardrop whose source is gone, counted from RecentNow.
//
// Returns:
//   - gofi.Plays: the plays, each with whether it can still play.
//
//nolint:mnd // The counts, ages and lengths are the boards' data.
func BoardPlays() gofi.Plays {
	hour, day := time.Hour, 24*time.Hour
	shown := []boardPlay{
		{boardDissolvedGirl, boardArtist, YouTubeKey, 2 * time.Minute, playlists.Available},
		{boardTeardrop, boardArtist, YouTubeKey, 8 * time.Minute, playlists.Available},
		{"Bonobo - Kerala", boardGrooveSalad, sources.RadioKey, hour + 5*time.Minute, playlists.Available},
		{"Tycho - Awake", boardGrooveSalad, sources.RadioKey, hour + 20*time.Minute, playlists.Available},
		{"Reckoner", boardRadiohead, sources.LocalKey, 3*hour + 5*time.Minute, playlists.Available},
		{boardGloryBox, boardPortishead, ServerKey, 3*hour + 40*time.Minute, playlists.Available},
		{boardRoygbiv, SearchArtist, sources.LocalKey, day, playlists.Available},
		{"Svefn-g-englar", boardSigurRos, sources.LocalKey, day + 2*hour, playlists.Available},
		{"Four Tet - Baby", "NTS Radio 1", sources.RadioKey, day + 4*hour, playlists.Available},
		{"Hyperballad", boardBjork, YouTubeKey, 2 * day, playlists.Available},
		{"Kiara", "Bonobo", YouTubeKey, 2*day + hour, playlists.Available},
		{"Unfinished Sympathy", boardArtist, sources.LocalKey, 4 * day, playlists.Available},
		{boardTeardrop, boardArtist, GoneServerKey, 11 * day, playlists.SourceGone},
		{"Archangel", boardBurial, ServerKey, 15 * day, playlists.Available},
		{"So What", "Miles Davis", sources.LocalKey, 425 * day, playlists.Available},
	}

	for i := len(shown); i < PlayCount; i++ {
		age := 430*day + time.Duration(i)*hour

		shown = append(shown, boardPlay{"Track", "Artist", sources.LocalKey, age, playlists.Available})
	}

	plays := gofi.Plays{
		Plays: make([]history.Play, 0, len(shown)), Found: make([]playlists.Availability, 0, len(shown)),
	}

	for i, each := range shown {
		play := history.Play{
			Started: RecentNow().Add(-each.age), Source: each.source, Ref: fmt.Sprintf("play-%04d", i),
			Title: each.title, Artist: each.artist, Album: "", AlbumRef: "", StreamTitle: "", ID: int64(PlayCount - i),
			Year: 0, Duration: MinSec(4, 0), Heard: 0,
		}

		switch {
		case each.source == sources.RadioKey:
			play.Title, play.Artist, play.StreamTitle, play.Duration = each.artist, "", each.title, 0
		case i == 0:
			play.Ref = LikedTracks()[PlayingVideo].Ref
		default:
			// The other plays keep refs of their own.
		}

		plays.Plays = append(plays.Plays, play)
		plays.Found = append(plays.Found, each.found)
	}

	return plays
}
