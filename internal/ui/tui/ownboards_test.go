// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// The sample data of the boards of gofi's own lists.
const (
	// boardLateNightID is the ID of Late Night, the gofi playlist the boards open.
	boardLateNightID = 3
	// boardLateNightTracks is how many entries Late Night holds.
	boardLateNightTracks = 27
	// boardOwnCursor is the row of the gofi playlists the boards' cursor is on: Late Night.
	boardOwnCursor = 2
	// boardOwnRows is how many of gofi's own lists the boards list: the two built in and four of
	// the user's.
	boardOwnRows = 6
)

// ownBoard sets up the TUI state of the Playlists boards of gofi's own lists, which play Dissolved
// Girl from YouTube: the gofi board, which lists Favorites, Recently played and four playlists
// with the cursor on Late Night, the same with the New playlist dialog open on Trip Hop, the
// Favorites and Recently played details, and Late Night's detail, with the Rename playlist dialog
// or the dialog that asks before it is deleted open over it, and three of its entries
// favorites.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func ownBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "playlists-120x36-gofi":
		// The board lists gofi's own lists alone.
	case "playlists-120x36-new-playlist":
		dialog := &nameDialog{
			save: nil, done: nil, run: nil, status: form.Status{Text: "", Tone: form.ToneNone}, title: newPlaylistTitle,
			action: createCopy, busy: creatingCopy, name: form.NewInput("Trip Hop"),
			focus: form.Focus{At: nameFieldControl, Count: nameControls}, gen: 0,
		}
		vw.dialog = dialog
	case "playlist-detail-120x36-favorites":
		vw.lists.shelf.detail = boardFavoritesDetail(t)
	case "playlist-detail-120x36-recently-played":
		vw.lists.shelf.detail = boardRecentDetail(t)
	case "playlist-detail-120x36-gofi", "playlist-detail-120x36-rename", "playlist-detail-120x36-delete":
		vw.lists.shelf.detail = boardLateNight(t)
		markTracks(vw, vw.lists.shelf.detail.tracks, "Hyperballad", "Unfinished Sympathy", "Roygbiv")
		lateNightDialogs(vw, board)
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab, vw.active = tabPlaylists, -1
	vw.lists.key, vw.lists.shelf.source, vw.lists.shelf.creates = sources.PlaylistsKey, ownName, true
	vw.lists.shelf.albumList.Cursor = boardOwnCursor

	deliver(vw.lists.shelf.albums, 0, boardOwnPage())

	if board != "playlists-120x36-gofi" && board != "playlists-120x36-new-playlist" {
		vw.marks.playing = boardPlayingMark(stateFor(board + ".txt"))
	}

	return true
}

// lateNightDialogs opens the dialog of Late Night's boards that show one: Rename playlist with
// its name in the field, or the dialog that asks before it is deleted.
//
// Parameters:
//   - vw: the state, which shows Late Night's detail.
//   - board: the board's name.
func lateNightDialogs(vw *view, board string) {
	detail := vw.lists.shelf.detail

	switch board {
	case "playlist-detail-120x36-rename":
		vw.dialog = &nameDialog{
			save: nil, done: nil, run: nil, status: form.Status{Text: "", Tone: form.ToneNone}, title: renamePlaylistTitle,
			action: dialog.SaveCopy, busy: status.SavingCopy, name: form.NewInput(detail.album.Title),
			focus: form.Focus{At: nameFieldControl, Count: nameControls}, gen: 0,
		}
	case "playlist-detail-120x36-delete":
		line := format.Join(playlistCount(sources.PlaylistsKey, detail.album.Tracks), playlistLength(detail.album.Duration))
		vw.dialog = panelConfirm{settingsConfirm: newSettingsConfirm(deleteCopy+" "+detail.album.Title, deleteCopy,
			[]confirmLine{{text: line, tone: theme.TextMuted}}, nil)}
	default:
		// The gofi playlist board shows no dialog.
	}
}

// boardOwnPage returns the rows of gofi's own lists the gofi board lists: Favorites, which
// counts 128 tracks, Recently played, which counts 1,204 plays, and the user's four playlists.
func boardOwnPage() sources.Page[sources.Album] {
	rows := make([]sources.Album, 0, boardOwnRows)
	rows = append(rows, playlistAlbum(new(ownList(favoritesRef, favoritesTitle, 128, hms(8, 41, 12)))),
		playlistAlbum(new(ownList(recentRef, recentTitle, 1204, 0))))

	// mine lists the user's playlists with their counts and lengths.
	mine := []struct {
		title  string
		length time.Duration
		tracks int
		id     int64
	}{
		{"Late Night", hms(1, 52, 40), boardLateNightTracks, boardLateNightID},
		{"Road Trip 2026", hms(5, 56, 2), 88, 4},
		{"Sunday Morning", hms(2, 21, 9), 35, 5},
		{"Bristol Sound", hms(2, 24, 55), 31, 6},
	}

	for _, each := range mine {
		rows = append(rows, playlistAlbum(&sources.Playlist{
			Source: sources.PlaylistsKey, Ref: gofi.Ref(each.id), Title: each.title, Owner: gofi.Owner, Count: each.tracks,
			Duration: each.length,
		}))
	}

	return sources.Page[sources.Album]{Items: rows, Total: len(rows)}
}

// boardLateNight returns Late Night's detail as its boards show it: its 27 entries, the first 15
// the board's, Glory Box's server gone, and the cursor on Black Steel. Its entries name the
// sources the sidebar lists, and Dissolved Girl is the video the boards play.
func boardLateNight(t *testing.T) *albumDetailState {
	t.Helper()

	// shown lists the entries the board shows, with their sources.
	shown := []struct {
		title, artist, source string
		length                time.Duration
	}{
		{"Teardrop", "Massive Attack", boardYouTubeKey, designtest.MinSec(5, 29)},
		{"Roads", "Portishead", designtest.ServerKey, designtest.MinSec(5, 5)},
		{"Dissolved Girl", "Massive Attack", boardYouTubeKey, designtest.MinSec(6, 5)},
		{"Pink Moon", "Nick Drake", sources.LocalKey, designtest.MinSec(2, 4)},
		{"Glory Box", "Portishead", "navidrome:9", designtest.MinSec(5, 6)},
		{"Kiara", "Bonobo", boardYouTubeKey, designtest.MinSec(3, 51)},
		{"Black Steel", "Tricky", boardYouTubeKey, designtest.MinSec(5, 39)},
		{"Hyperballad", "Björk", boardYouTubeKey, designtest.MinSec(5, 21)},
		{"Unfinished Sympathy", "Massive Attack", sources.LocalKey, designtest.MinSec(5, 8)},
		{"Archangel", "Burial", designtest.ServerKey, designtest.MinSec(3, 58)},
		{"Avril 14th", "Aphex Twin", boardYouTubeKey, designtest.MinSec(2, 5)},
		{"Roygbiv", "Boards of Canada", sources.LocalKey, designtest.MinSec(2, 31)},
		{"So What", "Miles Davis", sources.LocalKey, designtest.MinSec(9, 22)},
		{"Cherry-coloured Funk", "Cocteau Twins", sources.LocalKey, designtest.MinSec(3, 12)}, //nolint:misspell // The song's title.
		{"Breathe Me", "Sia", boardYouTubeKey, designtest.MinSec(4, 31)},
	}

	entries := make([]playlists.Entry, 0, boardLateNightTracks)
	tracks := make([]sources.Track, 0, boardLateNightTracks)

	for i := range boardLateNightTracks {
		each := shown[i%len(shown)]
		item := playback.Item{
			Source: each.source, Ref: fmt.Sprintf("late-%02d", i), Title: each.title, Artist: each.artist,
			Duration: each.length, From: playlists.Origin(boardLateNightID),
		}

		if i == 2 {
			item.Ref = likedVideos()[boardPlayingVideo].Ref
		}

		found := playlists.Available
		if item.Source == "navidrome:9" {
			found = playlists.SourceGone
		}

		entries = append(entries, playlists.Entry{Item: item, Position: i, Availability: found})
		tracks = append(tracks, entryTrack(&item))
	}

	row := boardOwnPage().Items[boardOwnCursor]
	detail := favoritesDetail(t, &row, &albumTracksMsg{
		key: sources.PlaylistsKey, ref: row.Ref, tracks: tracks, entries: entries, gen: 0, playlist: true,
	}, 6)
	detail.origins = entryOrigins(detail.entries, playlistsLineup())

	return detail
}

// lateNightPlayback returns the history state played from Late Night on YouTube: the YouTube
// boards' state with every entry naming Late Night as where it was queued from.
func lateNightPlayback() playback.State {
	st := youtubeBoardPlayback()

	for i := range st.Queue {
		st.Queue[i].Item.From = playlists.Origin(boardLateNightID)
	}

	return st
}
