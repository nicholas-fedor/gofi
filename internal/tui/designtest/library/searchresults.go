// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// What the search boards find for "boards".
const (
	// SearchArtist is the artist the search boards find.
	SearchArtist = "Boards of Canada"
	// geogaddi is an album of the artist's, which the Tracks board lists a track of.
	geogaddi = "Geogaddi"
)

// SearchResults returns the matches the Local group of the search boards shows for "boards", which
// are the artist, six albums, and 36 tracks.
//
// Returns:
//   - catalog.Results: the matches.
//
//nolint:mnd // The years and lengths are the boards' data.
func SearchResults() catalog.Results {
	albums := []struct {
		title string
		year  int
	}{
		{"Music Has the Right to Children", 1998},
		{geogaddi, 2002},
		{"Tomorrow’s Harvest", 2013},
		{"The Campfire Headphase", 2005},
		{"Trans Canada Highway", 2006},
		{"In a Beautiful Place Out in the Country", 2000},
	}

	tracks := []struct {
		title, album string
		length       time.Duration
	}{
		{"Roygbiv", albums[0].title, designtest.MinSec(2, 31)},
		{"Dayvan Cowboy", albums[4].title, designtest.MinSec(5, 0)},
		{"Olson", albums[0].title, designtest.MinSec(1, 31)},
		{"Reach for the Dead", albums[2].title, designtest.MinSec(4, 48)},
		{"Kid for Today", albums[5].title, designtest.MinSec(6, 44)},
		{"Telephasic Workshop", albums[0].title, designtest.MinSec(6, 35)},
		{"Music Is Math", albums[1].title, designtest.MinSec(5, 21)},
		{"Dawn Chorus", albums[1].title, designtest.MinSec(3, 55)},
		{"Chromakey Dreamcoat", albums[3].title, designtest.MinSec(5, 57)},
		{"Aquarius", albums[0].title, designtest.MinSec(5, 58)},
	}

	found := catalog.Results{
		Artists:   []catalog.Artist{{Source: source.LocalKey, Ref: SearchArtist, Name: SearchArtist, Albums: 6}},
		Albums:    nil,
		Tracks:    nil,
		Playlists: nil,
	}

	for _, album := range albums {
		found.Albums = append(found.Albums, catalog.Album{
			Added: time.Time{}, Source: source.LocalKey, Ref: SearchArtist + "\x1f" + album.title, Title: album.title,
			SortTitle: "",
			Artist:    SearchArtist, ArtistRef: "", Genre: "", Year: album.year, Tracks: 0, Duration: 0,
		})
	}

	for i := range 36 {
		track := catalog.Track{
			Source: source.LocalKey, Ref: fmt.Sprintf("/music/boc/%02d.flac", i+1),
			Title: fmt.Sprintf("Track %d", i+1), Artist: SearchArtist, ArtistRef: "", Album: albums[0].title,
			AlbumRef: "", Genre: "",
			Format: audio.Format{}, Gain: audio.Gain{}, Year: 0, Disc: 0, Number: 0, Duration: designtest.MinSec(4, 0),
		}

		if i < len(tracks) {
			track.Title, track.Album, track.Duration = tracks[i].title, tracks[i].album, tracks[i].length
		}

		found.Tracks = append(found.Tracks, track)
	}

	return found
}

// NavidromeSearchResults returns what the Navidrome server finds for "boards", which is the artist,
// one album, and two tracks.
//
// Returns:
//   - catalog.Results: the matches.
//
//nolint:mnd // The year and length are the board's data.
func NavidromeSearchResults() catalog.Results {
	tracks := make([]catalog.Track, 0, 2)

	for i, title := range []string{"Music Is Math", "Dawn Chorus"} {
		tracks = append(tracks, catalog.Track{
			Source: SearchNavidromeKey, Ref: fmt.Sprintf("tr-%d", i+1), Title: title, Artist: SearchArtist,
			ArtistRef: "", Album: geogaddi, AlbumRef: "", Genre: "", Format: audio.Format{}, Gain: audio.Gain{},
			Year: 0, Disc: 0, Number: 0, Duration: 0,
		})
	}

	return catalog.Results{
		Artists: []catalog.Artist{{Source: SearchNavidromeKey, Ref: "ar-1", Name: SearchArtist, Albums: 9}},
		Albums: []catalog.Album{{
			Added: time.Time{}, Source: SearchNavidromeKey, Ref: "al-1", Title: geogaddi, SortTitle: "",
			Artist:    SearchArtist,
			ArtistRef: "", Genre: "", Year: 2002, Tracks: 2, Duration: designtest.MinSec(9, 16),
		}},
		Tracks:    tracks,
		Playlists: nil,
	}
}

// YouTubeSearchResults returns what YouTube finds for "teardrop" on the search board. It has ten
// videos by their channels and ten playlists, of which the board shows the first five.
//
// Returns:
//   - catalog.Results: the matches.
//
//nolint:mnd // The lengths and counts are the board's data.
func YouTubeSearchResults() catalog.Results {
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

	found := catalog.Results{}

	for i, each := range videos {
		ref := fmt.Sprintf("vsearch%04d", i)

		found.Tracks = append(found.Tracks, YouTubeVideo(ref, each.title, each.channel, each.length))
	}

	for i, each := range playlists {
		found.Playlists = append(found.Playlists, catalog.Playlist{
			Source: accounts.YouTubeKey, Ref: fmt.Sprintf("PLsearch%02d", i), Title: each.title, Owner: each.owner,
			Count: each.videos, Duration: 0,
			Smart: false, ReadOnly: false,
		})
	}

	return found
}

// YouTubeVideo returns a YouTube video as the boards list it.
//
// The video is a track of the YouTube source. Its channel shows as the artist, and the video is
// its own album.
//
// Parameters:
//   - ref: the video's ref, which is also its album's.
//   - title: the video's title.
//   - channel: the channel, which shows as the artist.
//   - length: how long the video plays.
//
// Returns:
//   - catalog.Track: the video.
func YouTubeVideo(ref, title, channel string, length time.Duration) catalog.Track {
	return catalog.Track{
		Source: accounts.YouTubeKey, Ref: ref, Title: title, Artist: channel, ArtistRef: "", Album: "", AlbumRef: ref,
		Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0, Disc: 0, Number: 0, Duration: length,
	}
}
