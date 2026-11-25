// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// The SoundCloud source of the SoundCloud boards. No fake SoundCloud's catalog holds its sample
// data, so the boards give the views their rows as the YouTube boards do.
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

// soundcloudBoard sets up the TUI state of the SoundCloud boards. They are the Sources board with
// the SoundCloud card after Plex and the Add SoundCloud dialog over the Sources board with the app
// typed in. They also include the dialog's wait for approval and the Playlists view on the account.
// The last is the search for "teardrop" of every source, which SoundCloud answered with ten tracks
// and ten playlists.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a SoundCloud board.
func soundcloudBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	width, height := boardSize(board)
	listed := playlistsview.Source{
		Lists: &playlists.PlaylistLister{Listing: soundcloudPlaylistRows()}, Key: boardSoundCloudKey, Name: "SoundCloud",
	}

	switch board {
	case "sources-120x36-soundcloud":
		soundcloudSourcesBoard(t).show(vw)

		return true
	case "flow-add-soundcloud-120x36", "flow-add-soundcloud-120x36-authorize":
		boardSources(t).show(vw)
		showDialog(vw, soundcloudFlowBoard(t, board))

		return true
	case "playlists-120x36-soundcloud":
		// The board highlights Late Night Drive, the third playlist.
		vw.views.Lists = boardPlaylistsView(t, width, height, listed, nil, 2)
	case "search-120x36-soundcloud":
		vw.search = soundcloudSearchState(t, searchRows(36))
		vw.views.Lists = boardPlaylistsView(t, width, height, listed, nil, 0)
	default:
		return false
	}

	vw.lineup = soundcloudLineup()
	vw.tab, vw.active = panelview.TabPlaylists, len(vw.lineup)-1

	if vw.search.Showing() {
		// The search counts albums, which SoundCloud lists none of.
		vw.lineup = withCounts(vw.lineup, map[string]int{source.LocalKey: menuLocalCount, designtest.ServerKey: menuServerCount})
		markSoundCloudSearch(vw)
	}

	return true
}

// boardSoundCloudSource returns the SoundCloud source the boards list, connected and in search,
// named after its kind.
//
// Returns:
//   - source.Connection: the source.
func boardSoundCloudSource() source.Connection {
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	return source.Connection{
		Browser: nil, Searcher: tested, Test: tested.Test, Err: nil, Key: boardSoundCloudKey,
		Name: "SoundCloud", Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: soundcloudHost, Status: source.StatusConnected,
		InSearch: true, PlaylistsOnly: true,
	}
}

// soundcloudSourcesBoard returns the Sources view of the SoundCloud card board. It is the Sources
// board with the SoundCloud source after Plex, whose last test read nick's account and its six
// playlists. The focus is on Navidrome, as on the Sources board.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesBoard: the board.
func soundcloudSourcesBoard(t *testing.T) *sourcesBoard {
	t.Helper()

	src := boardSoundCloudSource()
	account := &accountstest.SummarizingServer{
		Err: nil, Tests: 0,
		Account:   source.Tested{User: boardSoundCloudUser, Playlists: boardSoundCloudPlaylists, Counted: true},
		Summaries: 0,
	}
	src.Searcher, src.Test = account, account.Test

	board := boardSources(t, boardSource{src: src, acct: accountstest.SoundCloudAccount()})

	_, ok := board.view.Update(board.view.Test(boardSoundCloudKey)())
	require.True(t, ok)

	return board
}

// soundcloudFlowBoard returns the dialog a SoundCloud flow board shows. One is the form with a
// client ID too long to show whole typed in and a 32-character client secret, which has the focus.
// The other is the wait for approval with the focus in the empty address field.
//
// Parameters:
//   - t: the test.
//   - board: the board's name.
//
// Returns:
//   - dialog.Dialog: the dialog.
func soundcloudFlowBoard(t *testing.T, board string) dialog.Dialog {
	t.Helper()

	if board == "flow-add-soundcloud-120x36-authorize" {
		d, _ := startedDialog(t, accountstest.NewSoundCloud(t, new(boardSoundCloudSource())))

		return d
	}

	d := soundcloudDialog(t, accountstest.NewSoundCloud(t, new(boardSoundCloudSource())))

	d.Paste("a3Fq9ZkR2mXw7LpT0vBn4CyH6sJd8EuQ")
	d.Key("tab", "")
	d.Paste("Rk2xV9mPq4LtW7nB0cZs3HyD8fJu6EaG")

	return d
}

// soundcloudLineup returns the sources the SoundCloud Playlists board's sidebar lists. They are the
// source menu boards' sources with SoundCloud after them, connected. Each counts its playlists once
// the Playlists view listed them, as Navidrome's 11 and SoundCloud's 6 are.
//
// Returns:
//   - []sourcelist.Choice: the sources.
func soundcloudLineup() []sourcelist.Choice {
	lineup := append(designMenu(), sourcelist.Choice{
		Key: boardSoundCloudKey, Name: "SoundCloud", Count: 0, Status: source.StatusConnected, Counted: false,
	})

	return withCounts(lineup, map[string]int{
		designtest.ServerKey: boardServerPlaylists, boardSoundCloudKey: boardSoundCloudPlaylists,
	})
}

// soundcloudPlaylistRows returns the six playlists the SoundCloud Playlists board lists: Likes,
// Reposts, then the account's own playlists and the ones it saved, with the board's counts and
// lengths.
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
		{soundcloud.LikesRef, "Likes", boardSoundCloudUser, playlists.HMS(19, 42, 10), 286},
		{soundcloud.RepostsRef, "Reposts", boardSoundCloudUser, playlists.HMS(3, 51, 26), 57},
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
		})
	}

	return rows
}

// soundcloudBoardPlayback returns the history state played from Likes on SoundCloud: every entry
// comes from the boards' SoundCloud source and names Likes as where it was queued from.
//
// Returns:
//   - playback.State: the state.
func soundcloudBoardPlayback() playback.State {
	st := designtest.HistoryState()

	for i := range st.Queue {
		st.Queue[i].Item.Source = boardSoundCloudKey
		st.Queue[i].Item.From = catalog.Origin{Source: boardSoundCloudKey, Ref: soundcloud.LikesRef}
	}

	return st
}

// soundcloudSearchState returns the search the SoundCloud search board shows for "teardrop". Local
// answered in 18 ms with Mezzanine's Teardrop. Jellyfin is still searching. Navidrome timed out.
// Plex is out of search. SoundCloud answered in 1.4 s with ten tracks and ten playlists, one track
// a preview alone and one blocked. The cursor is on SoundCloud's first track. The panel is rows
// lines tall inside.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search.
func soundcloudSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	members := append(library.IdleSearchMembers(t), search.Participant{
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
		Key:      boardSoundCloudKey, Name: "SoundCloud", InSearch: true,
	})

	teardrop := catalog.Results{Tracks: []catalog.Track{{
		Source: source.LocalKey, Ref: "/music/teardrop.flac", Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
		Duration: designtest.MinSec(5, 29),
	}}}

	s := boardSearch(t, &searchBoard{
		members: members, query: "teardrop", rows: rows, gone: boardAvailability,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey:    {Results: teardrop, Took: 18 * time.Millisecond},
				navidromeKey:       {Err: search.ErrTimedOut, Took: 5 * time.Second},
				boardSoundCloudKey: {Results: soundcloudResults(), Took: 1400 * time.Millisecond},
			},
			Pending: []string{jellyfinKey},
		},
	})

	// The results take the focus, and the cursor moves on from Local's track to SoundCloud's first.
	s.Key(keymap.Down, "")
	s.Key(keymap.NextFocus, "")

	return s
}

// soundcloudResults returns what SoundCloud finds for "teardrop" on the search board: ten tracks,
// by their uploaders, and ten playlists, of which the board shows the first five.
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
		})
	}

	return found
}

// boardAvailability reports the search board's preview and blocked tracks, as the SoundCloud
// source's listings say of them.
//
// Parameters:
//   - _: the track's source.
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: the track's availability.
func boardAvailability(_, ref string) catalog.Availability {
	switch ref {
	case boardPreviewRef:
		return catalog.PreviewOnly
	case boardBlockedRef:
		return catalog.Unavailable
	default:
		return catalog.Available
	}
}

// markSoundCloudSearch marks the search board's favorite track, Teardrop (Dub Version).
//
// Parameters:
//   - vw: the state of the board.
func markSoundCloudSearch(vw *boardState) {
	vw.marks.Set(favorites.TrackKey(boardSoundCloudKey, boardDubRef), true)
}
