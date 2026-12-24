// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// The SoundCloud source of the SoundCloud boards. A fake SoundCloud's catalog lacks its sample
// data, and the boards give the views their rows as the YouTube boards do.
const (
	// boardSoundCloudKey is the key of the boards' SoundCloud source.
	boardSoundCloudKey = "soundcloud:6"
	// boardSoundCloudPlaylists is how many playlists the boards' SoundCloud account lists, Likes
	// and Reposts among them.
	boardSoundCloudPlaylists = 6
	// boardSoundCloudUser is the account's username.
	boardSoundCloudUser = "nick"
	// boardPreviewRef is the track SoundCloud serves the account a preview of alone.
	boardPreviewRef = "soundcloud:tracks:902"
	// boardBlockedRef is the track SoundCloud does not stream to the account.
	boardBlockedRef = "soundcloud:tracks:906"
	// boardDubRef is the favorite track of the search board.
	boardDubRef = "soundcloud:tracks:905"
)

// boardSoundCloudSource returns the SoundCloud source the boards list, connected and in search,
// named after its kind.
//
// Returns:
//   - source.Connection: the source.
func boardSoundCloudSource() source.Connection {
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	return source.Connection{
		Browser: nil, Searcher: tested, Check: tested.Check, Test: tested.Test, Err: nil, Key: boardSoundCloudKey,
		Name: "SoundCloud", Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: soundcloudHost, Status: source.StatusConnected,
		InSearch: true, PlaylistsOnly: true,
	}
}

// soundcloudPlaylistRows returns the six playlists the SoundCloud Playlists board lists. Likes and
// Reposts come first, then the account's own playlists and the ones it saved, with the board's
// counts and lengths.
//
// Returns:
//   - []catalog.Playlist: the playlists.
func soundcloudPlaylistRows() []catalog.Playlist {
	// playlists lists the board's rows with their track counts and lengths.
	playlists := []struct {
		ref, title, owner string
		length            time.Duration
		tracks            int
	}{
		{"likes", "Likes", boardSoundCloudUser, playlists.HMS(19, 42, 10), 286},
		{"reposts", "Reposts", boardSoundCloudUser, playlists.HMS(3, 51, 26), 57},
		{"soundcloud:playlists:801", "Late Night Drive", boardSoundCloudUser, playlists.HMS(2, 8, 44), 32},
		{"soundcloud:playlists:802", "Bristol Underground", boardSoundCloudUser, playlists.HMS(3, 2, 15), 41},
		{"soundcloud:playlists:803", "Deep Cuts Vol. 3", "Lowlight Records", playlists.HMS(1, 47, 30), 24},
		{"soundcloud:playlists:804", "Ambient Mornings", "Field Notes", playlists.HMS(1, 22, 9), 18},
	}

	rows := make([]catalog.Playlist, 0, len(playlists))

	for _, each := range playlists {
		rows = append(rows, catalog.Playlist{
			Source: boardSoundCloudKey, Ref: each.ref, Title: each.title, Owner: each.owner, Count: each.tracks,
			Duration: each.length,
			Smart:    false, ReadOnly: false,
		})
	}

	return rows
}

// soundcloudBoardPlayback returns the history state played from Likes on SoundCloud. Every entry
// comes from the boards' SoundCloud source and names Likes as where it was queued from.
//
// Returns:
//   - playback.State: the state.
func soundcloudBoardPlayback() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = boardSoundCloudKey
		st.Queue[i].Item.From = catalog.Origin{Source: boardSoundCloudKey, Ref: "likes"}
	}

	return st
}

// soundcloudResults returns what SoundCloud finds for "teardrop" on the search board. It has ten
// tracks, by their uploaders, and ten playlists, of which the board shows the first five.
//
// Returns:
//   - catalog.Results: the matches.
func soundcloudResults() catalog.Results {
	// tracks lists the tracks in SoundCloud's order.
	tracks := []struct {
		title, uploader string
		length          time.Duration
	}{
		{"Teardrop (Ambient Rework)", "Lowlight Records", designtest.MinSec(6, 12)},
		{"Massive Attack - Teardrop", "Massive Attack", designtest.MinSec(5, 29)},
		{"Teardrop (Live at Glastonbury)", "Field Notes", designtest.MinSec(5, 48)},
		{"Teardrop Cover", "Nina Sato", designtest.MinSec(4, 3)},
		{"Teardrop (Dub Version)", "Dubwise Collective", designtest.MinSec(6, 40)},
		{"Teardrop (Mad Professor Mix)", "Mad Professor", designtest.MinSec(7, 2)},
		{"Teardrops", "Elsa Hart", designtest.MinSec(3, 37)},
		{"Teardrop - Piano Version", "Keys & Covers", designtest.MinSec(4, 58)},
		{"Teardrop x Angel Mashup", "DJ Halcyon", designtest.MinSec(5, 15)},
		{"Teardrop Sessions Ep. 4", "Night Shift Radio", designtest.MinSec(58, 21)},
	}

	// playlists lists the playlists in SoundCloud's order, with their track counts.
	playlists := []struct {
		title, owner string
		tracks       int
	}{
		{"Teardrop Remixes", "Lowlight Records", 12},
		{"Trip Hop Essentials", "Field Notes", 48},
		{"Songs Like Teardrop", "Night Shift Radio", 30},
		{"Bristol Sound", "Dubwise Collective", 25},
		{"Late Night Covers", "Keys & Covers", 18},
		{"Mezzanine Reworked", "Lowlight Records", 9},
		{"Bristol Trip Hop", "Field Notes", 64},
		{"Downtempo Nights", "Night Shift Radio", 40},
		{"Dub Classics", "Dubwise Collective", 33},
		{"Piano Covers", "Keys & Covers", 21},
	}

	found := catalog.Results{}

	for i, each := range tracks {
		found.Tracks = append(found.Tracks, catalog.Track{
			Source: boardSoundCloudKey, Ref: fmt.Sprintf("soundcloud:tracks:%d", 901+i), Title: each.title,
			Artist: each.uploader, Duration: each.length,
		})
	}

	for i, each := range playlists {
		found.Playlists = append(found.Playlists, catalog.Playlist{
			Source: boardSoundCloudKey, Ref: fmt.Sprintf("soundcloud:playlists:%d", 811+i), Title: each.title,
			Owner: each.owner, Count: each.tracks,
			Smart: false, ReadOnly: false,
		})
	}

	return found
}
