// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	librarytest "github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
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
	found availability.Availability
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
	found availability.Availability
}

// The counts and lengths of gofi's built-in lists as the gofi board lists them.
const (
	// PlayCount is how many plays the Recently played board lists.
	PlayCount = 1204
	// favoriteTracks is how many favorite tracks the Favorites board lists.
	favoriteTracks = 128
	// favoritesLength is how long the favorite tracks last in all, 8 hours, 41 minutes and 12
	// seconds, as the gofi board lists Favorites.
	favoritesLength = 8*time.Hour + 41*time.Minute + 12*time.Second
)

// RecentNow returns the time the Recently played board's plays count from, which is the evening of
// Tuesday, October 13, 2026.
//
// Returns:
//   - [time.Time]: the time.
func RecentNow() time.Time {
	return time.Date(2026, time.October, 13, 20, 0, 0, 0, time.UTC)
}

// BoardFavorites returns the favorites that the Favorites board lists.
//
// It returns 148 of them, newest first: 128 tracks, 12 albums, 5 artists and 3 stations. The first
// 15 are the board's. Teardrop's source is gone and Svefn-g-englar's file is missing. Dissolved
// Girl is the video the boards play. The tracks after the board's last as long as the gofi board
// says Favorites lasts in all.
//
// Returns:
//   - []favorites.Favorite: the favorites.
//
//nolint:funlen,mnd,revive // The function is the board's data, and its rows are too wide for one line each.
func BoardFavorites() []favorites.Favorite {
	shown := []boardFavorite{
		{
			"Reckoner", librarytest.BoardRadiohead, source.LocalKey, designtest.MinSec(4, 50), favorites.KindTrack,
			availability.Available,
		},
		{
			"In Rainbows", librarytest.BoardRadiohead, source.LocalKey, designtest.MinSec(42, 39), favorites.KindAlbum,
			availability.Available,
		},
		{
			boardDissolvedGirl, designtest.BoardArtist, accounts.YouTubeKey, designtest.MinSec(6, 5),
			favorites.KindTrack, availability.Available,
		},
		{boardGrooveSalad, "", source.RadioKey, 0, favorites.KindStation, availability.Available},
		{designtest.BoardArtist, "", designtest.ServerKey, 0, favorites.KindArtist, availability.Available},
		{
			boardTeardrop, designtest.BoardArtist, GoneServerKey, designtest.MinSec(5, 29), favorites.KindTrack,
			availability.SourceGone,
		},
		{
			"Mezzanine", designtest.BoardArtist, designtest.ServerKey, designtest.MinSec(63, 23), favorites.KindAlbum,
			availability.Available,
		},
		{
			"Hyperballad", librarytest.BoardBjork, accounts.YouTubeKey, designtest.MinSec(5, 21), favorites.KindTrack,
			availability.Available,
		},
		{librarytest.SearchArtist, "", source.LocalKey, 0, favorites.KindArtist, availability.Available},
		{
			boardGloryBox, designtest.BoardPortishead, designtest.ServerKey, designtest.MinSec(5, 6),
			favorites.KindTrack, availability.Available,
		},
		{
			"Selected Ambient Works 85–92", boardAphexTwin, source.LocalKey, designtest.MinSec(74, 26),
			favorites.KindAlbum,
			availability.Available,
		},
		{
			boardRoygbiv, librarytest.SearchArtist, source.LocalKey, designtest.MinSec(2, 31), favorites.KindTrack,
			availability.Available,
		},
		{"NTS Radio 1", "", source.RadioKey, 0, favorites.KindStation, availability.Available},
		{
			"Unfinished Sympathy", designtest.BoardArtist, source.LocalKey, designtest.MinSec(5, 8),
			favorites.KindTrack,
			availability.Available,
		},
		{
			"Svefn-g-englar", boardSigurRos, source.LocalKey, designtest.MinSec(10, 4), favorites.KindTrack,
			availability.Missing,
		},
	}

	shownTracks, shownLength := 0, time.Duration(0)

	for _, each := range shown {
		if each.kind == favorites.KindTrack {
			shownTracks, shownLength = shownTracks+1, shownLength+each.length
		}
	}

	// rest counts the favorites of each kind after the board's, to the board's totals.
	rest := []struct {
		kind  favorites.Kind
		count int
	}{
		{favorites.KindTrack, favoriteTracks - shownTracks},
		{favorites.KindAlbum, 9},
		{favorites.KindArtist, 3},
		{favorites.KindStation, 1},
	}

	// The tracks after the board's share the rest of Favorites' length, the first of them a second
	// longer than the others where it does not share evenly.
	left := int((favoritesLength - shownLength) / time.Second)
	seconds, longer := left/rest[0].count, left%rest[0].count

	for _, each := range rest {
		for i := range each.count {
			title, length := fmt.Sprintf("%s %d", each.kind, i), designtest.MinSec(3, 0)

			if each.kind == favorites.KindTrack {
				length = time.Duration(seconds) * time.Second
				if i < longer {
					length += time.Second
				}
			}

			shown = append(shown, boardFavorite{title, "Artist", source.LocalKey, length, each.kind, availability.Available})
		}
	}

	favs := make([]favorites.Favorite, 0, len(shown))

	for i, each := range shown {
		fav := favorites.Favorite{
			Added: time.Time{}, Source: each.source, Ref: fmt.Sprintf("fav-%03d", i),
			Title: each.title, Artist: each.artist, ArtistRef: "", Album: "", AlbumRef: "", Year: 0, Duration: each.length,
			Kind: each.kind, Availability: each.found,
		}

		if each.title == boardDissolvedGirl {
			fav.Ref = LikedTracks()[PlayingVideo].Ref
		}

		favs = append(favs, fav)
	}

	return favs
}

// BoardPlays returns the plays the Recently played board lists, counted from RecentNow. It returns
// 1,204 of them, newest first, and the first 15 are the board's. The newest is Dissolved Girl,
// which plays. The plays of two stations are named by what their streams said was on air. An older
// Teardrop's source is gone.
//
// Returns:
//   - library.Plays: the plays, each with whether it can still play.
//
//nolint:mnd // The counts, ages and lengths are the boards' data.
func BoardPlays() library.Plays {
	hour, day := time.Hour, 24*time.Hour
	shown := []boardPlay{
		{boardDissolvedGirl, designtest.BoardArtist, accounts.YouTubeKey, 2 * time.Minute, availability.Available},
		{boardTeardrop, designtest.BoardArtist, accounts.YouTubeKey, 8 * time.Minute, availability.Available},
		{"Bonobo - Kerala", boardGrooveSalad, source.RadioKey, hour + 5*time.Minute, availability.Available},
		{"Tycho - Awake", boardGrooveSalad, source.RadioKey, hour + 20*time.Minute, availability.Available},
		{"Reckoner", librarytest.BoardRadiohead, source.LocalKey, 3*hour + 5*time.Minute, availability.Available},
		{
			boardGloryBox, designtest.BoardPortishead, designtest.ServerKey, 3*hour + 40*time.Minute,
			availability.Available,
		},
		{boardRoygbiv, librarytest.SearchArtist, source.LocalKey, day, availability.Available},
		{"Svefn-g-englar", boardSigurRos, source.LocalKey, day + 2*hour, availability.Available},
		{"Four Tet - Baby", "NTS Radio 1", source.RadioKey, day + 4*hour, availability.Available},
		{"Hyperballad", librarytest.BoardBjork, accounts.YouTubeKey, 2 * day, availability.Available},
		{"Kiara", "Bonobo", accounts.YouTubeKey, 2*day + hour, availability.Available},
		{"Unfinished Sympathy", designtest.BoardArtist, source.LocalKey, 4 * day, availability.Available},
		{boardTeardrop, designtest.BoardArtist, GoneServerKey, 11 * day, availability.SourceGone},
		{"Archangel", boardBurial, designtest.ServerKey, 15 * day, availability.Available},
		{"So What", "Miles Davis", source.LocalKey, 425 * day, availability.Available},
	}

	for i := len(shown); i < PlayCount; i++ {
		age := 430*day + time.Duration(i)*hour

		shown = append(shown, boardPlay{"Track", "Artist", source.LocalKey, age, availability.Available})
	}

	plays := library.Plays{
		Plays: make([]history.Play, 0, len(shown)), Found: make([]availability.Availability, 0, len(shown)),
	}

	for i, each := range shown {
		play := history.Play{
			Started: RecentNow().Add(-each.age), Source: each.source, Ref: fmt.Sprintf("play-%04d", i),
			Title: each.title, Artist: each.artist, ArtistRef: "", Album: "", AlbumRef: "", StreamTitle: "",
			ID:   int64(PlayCount - i),
			Year: 0, Duration: designtest.MinSec(4, 0), Heard: 0,
		}

		switch {
		case each.source == source.RadioKey:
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
