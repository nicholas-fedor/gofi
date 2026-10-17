// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// The counts of the Favorites and Recently played boards.
const (
	// boardPlayCount is how many plays the Recently played board lists.
	boardPlayCount = 1204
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
	// age is how long before recentNow the play started.
	age time.Duration
	// found tells whether it can still play.
	found playlists.Availability
}

// recentNow returns the time the Recently played board's plays count from: the evening of
// Tuesday 13 October 2026.
func recentNow() time.Time {
	return time.Date(2026, time.October, 13, 20, 0, 0, 0, time.UTC)
}

// boardFavoritesDetail returns the Favorites detail as its board shows it: 148 favorites, newest
// first, of which 128 tracks, 12 albums, 5 artists and 3 stations, the first 15 the board's, with
// Teardrop's source gone, Svefn-g-englar's file missing and the cursor on Mezzanine.
func boardFavoritesDetail(t *testing.T) *albumDetailState {
	t.Helper()

	shown := []boardFavorite{
		{"Reckoner", "Radiohead", sources.LocalKey, designtest.MinSec(4, 50), favorites.KindTrack, playlists.Available},
		{"In Rainbows", "Radiohead", sources.LocalKey, designtest.MinSec(42, 39), favorites.KindAlbum, playlists.Available},
		{"Dissolved Girl", "Massive Attack", boardYouTubeKey, designtest.MinSec(6, 5), favorites.KindTrack, playlists.Available},
		{"SomaFM · Groove Salad", "", sources.RadioKey, 0, favorites.KindStation, playlists.Available},
		{"Massive Attack", "", designtest.ServerKey, 0, favorites.KindArtist, playlists.Available},
		{"Teardrop", "Massive Attack", "navidrome:9", designtest.MinSec(5, 29), favorites.KindTrack, playlists.SourceGone},
		{"Mezzanine", "Massive Attack", designtest.ServerKey, designtest.MinSec(63, 23), favorites.KindAlbum, playlists.Available},
		{"Hyperballad", "Björk", boardYouTubeKey, designtest.MinSec(5, 21), favorites.KindTrack, playlists.Available},
		{"Boards of Canada", "", sources.LocalKey, 0, favorites.KindArtist, playlists.Available},
		{"Glory Box", "Portishead", designtest.ServerKey, designtest.MinSec(5, 6), favorites.KindTrack, playlists.Available},
		{"Selected Ambient Works 85–92", "Aphex Twin", sources.LocalKey, designtest.MinSec(74, 26), favorites.KindAlbum, playlists.Available},
		{"Roygbiv", "Boards of Canada", sources.LocalKey, designtest.MinSec(2, 31), favorites.KindTrack, playlists.Available},
		{"NTS Radio 1", "", sources.RadioKey, 0, favorites.KindStation, playlists.Available},
		{"Unfinished Sympathy", "Massive Attack", sources.LocalKey, designtest.MinSec(5, 8), favorites.KindTrack, playlists.Available},
		{"Svefn-g-englar", "Sigur Rós", sources.LocalKey, designtest.MinSec(10, 4), favorites.KindTrack, playlists.Missing},
	}

	// rest counts the favorites of each kind after the board's, to the board's totals.
	rest := []struct {
		kind  favorites.Kind
		count int
	}{{favorites.KindTrack, 120}, {favorites.KindAlbum, 9}, {favorites.KindArtist, 3}, {favorites.KindStation, 1}}

	for _, each := range rest {
		for i := range each.count {
			shown = append(shown, boardFavorite{
				fmt.Sprintf("%s %d", each.kind, i), "Artist", sources.LocalKey, designtest.MinSec(3, 0), each.kind, playlists.Available,
			})
		}
	}

	msg := albumTracksMsg{key: sources.PlaylistsKey, ref: favoritesRef, gen: 0, playlist: true}

	for i, each := range shown {
		fav := favorites.Favorite{
			Source: each.source, Ref: fmt.Sprintf("fav-%03d", i), Title: each.title, Artist: each.artist,
			Duration: each.length, Kind: each.kind, Availability: each.found,
		}

		if each.title == "Dissolved Girl" {
			fav.Ref = likedVideos()[boardPlayingVideo].Ref
		}

		msg.favorites = append(msg.favorites, fav)
		msg.tracks = append(msg.tracks, favoriteTrack(&fav))
	}

	row := boardOwnPage().Items[0]
	detail := favoritesDetail(t, &row, &msg, 6)
	detail.origins = favoriteOrigins(detail.favorites, playlistsLineup())

	return detail
}

// boardRecentDetail returns the Recently played detail as its board shows it: 1,204 plays,
// newest first, the first 15 the board's, the newest Dissolved Girl, which plays, the plays of
// two stations by what their streams said was on air, and an older Teardrop whose source is
// gone, with the cursor on Glory Box, counted from recentNow.
func boardRecentDetail(t *testing.T) *albumDetailState {
	t.Helper()

	hour, day := time.Hour, 24*time.Hour
	shown := []boardPlay{
		{"Dissolved Girl", "Massive Attack", boardYouTubeKey, 2 * time.Minute, playlists.Available},
		{"Teardrop", "Massive Attack", boardYouTubeKey, 8 * time.Minute, playlists.Available},
		{"Bonobo - Kerala", "SomaFM · Groove Salad", sources.RadioKey, hour + 5*time.Minute, playlists.Available},
		{"Tycho - Awake", "SomaFM · Groove Salad", sources.RadioKey, hour + 20*time.Minute, playlists.Available},
		{"Reckoner", "Radiohead", sources.LocalKey, 3*hour + 5*time.Minute, playlists.Available},
		{"Glory Box", "Portishead", designtest.ServerKey, 3*hour + 40*time.Minute, playlists.Available},
		{"Roygbiv", "Boards of Canada", sources.LocalKey, day, playlists.Available},
		{"Svefn-g-englar", "Sigur Rós", sources.LocalKey, day + 2*hour, playlists.Available},
		{"Four Tet - Baby", "NTS Radio 1", sources.RadioKey, day + 4*hour, playlists.Available},
		{"Hyperballad", "Björk", boardYouTubeKey, 2 * day, playlists.Available},
		{"Kiara", "Bonobo", boardYouTubeKey, 2*day + hour, playlists.Available},
		{"Unfinished Sympathy", "Massive Attack", sources.LocalKey, 4 * day, playlists.Available},
		{"Teardrop", "Massive Attack", "navidrome:9", 11 * day, playlists.SourceGone},
		{"Archangel", "Burial", designtest.ServerKey, 15 * day, playlists.Available},
		{"So What", "Miles Davis", sources.LocalKey, 425 * day, playlists.Available},
	}

	for i := len(shown); i < boardPlayCount; i++ {
		shown = append(shown, boardPlay{"Track", "Artist", sources.LocalKey, 430*day + time.Duration(i)*hour, playlists.Available})
	}

	msg := albumTracksMsg{key: sources.PlaylistsKey, ref: recentRef, gen: 0, playlist: true}

	for i, each := range shown {
		play := history.Play{
			Started: recentNow().Add(-each.age), Source: each.source, Ref: fmt.Sprintf("play-%04d", i),
			Title: each.title, Artist: each.artist, ID: int64(boardPlayCount - i), Duration: designtest.MinSec(4, 0),
		}

		switch {
		case each.source == sources.RadioKey:
			play.Title, play.Artist, play.StreamTitle, play.Duration = each.artist, "", each.title, 0
		case i == 0:
			play.Ref = likedVideos()[boardPlayingVideo].Ref
		default:
			// The other plays keep refs of their own.
		}

		msg.plays.plays = append(msg.plays.plays, play)
		msg.plays.found = append(msg.plays.found, each.found)
		msg.tracks = append(msg.tracks, playTrack(&play))
	}

	row := boardOwnPage().Items[1]
	detail := favoritesDetail(t, &row, &msg, 5)
	detail.now = recentNow
	detail.origins = playOrigins(&detail.plays, playlistsLineup())

	return detail
}
