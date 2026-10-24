// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// sourcesBoard is a Sources view as a board shows it, with the source set its cards show and
// the admin that read their details.
type sourcesBoard struct {
	// set holds the sources.
	set *sourceSet
	// view is the Sources view.
	view *sourcesview.State
	// admin is the admin the view reads its details from.
	admin *designtest.SourceAdmin
}

// boardSource is a source that joins the Sources board's, with the account its details come
// from.
type boardSource struct {
	// src is the source.
	src roster.Source
	// acct is its account.
	acct accounts.Account
}

// The fake stands in for a connected server's searcher.
var _ search.Searcher = (*designtest.TestedServer)(nil)

// show puts the board's Sources view on the Sources tab of vw, with the sidebar listing its
// sources.
//
// Parameters:
//   - vw: the TUI state.
func (b *sourcesBoard) show(vw *view) {
	vw.tab, vw.sources, vw.lineup = tabSources, b.view, menuEntries(b.set, kindAlbums)
}

// testSources returns the Sources view of list with an admin that answers nothing, whose calls
// run at once under the test's context and whose failures are logged nowhere.
func testSources(t *testing.T, list []roster.Source) *sourcesview.State {
	t.Helper()

	log := zerolog.Nop()

	return newSourcesView(newSourceSet(t.Context(), list), designtest.NewSourceAdmin(), designtest.Run(t), &log)
}

// loggedSources returns the Sources view of list with an admin that answers nothing, whose
// calls run at once under the test's context, the source set it shows, the admin, and the buffer
// its failures are logged to.
func loggedSources(
	t *testing.T, list []roster.Source,
) (*sourcesview.State, *sourceSet, *designtest.SourceAdmin, *bytes.Buffer) {
	t.Helper()

	admin := designtest.NewSourceAdmin()

	var out bytes.Buffer

	log := zerolog.New(&out)
	set := newSourceSet(t.Context(), list)

	return newSourcesView(set, admin, designtest.Run(t), &log), set, admin, &out
}

// boardLineup returns the sources the Sources board lists: the local files, Jellyfin and
// Navidrome connected and in search, and Plex out of search with its credentials missing.
// Jellyfin and Navidrome answer their tests through server.
func boardLineup(server *designtest.TestedServer) []roster.Source {
	return []roster.Source{
		{
			Browser: nil, Searcher: nil, Err: nil, Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey,
			Status: accounts.StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Err: nil, Key: designtest.JellyfinKey, Name: "Jellyfin",
			Kind: accounts.KindJellyfin, Status: accounts.StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Err: nil, Key: designtest.ServerKey, Name: boardServerName,
			Kind: accounts.KindSubsonic, Status: accounts.StatusConnected, InSearch: true,
		},
		{
			Browser: roster.Unreachable{Err: nil}, Searcher: roster.Unreachable{Err: nil},
			Err: fmt.Errorf("connect Plex: %w: %w", sources.ErrSignIn, secrets.ErrNotFound), Key: designtest.PlexKey,
			Name: "Plex", Kind: accounts.KindPlex, Status: accounts.StatusSignIn, InSearch: false,
		},
	}
}

// boardSources returns the Sources view of the Sources board, with more sources joining its own
// in display order, whose accounts the admin reads too: the board's sources with their album
// counts, the details the admin reads, the music folders being scanned and watched, and
// Navidrome focused.
//
// Parameters:
//   - t: the test.
//   - more: the sources that join the board's, each with its account, or none.
//
// Returns:
//   - *sourcesBoard: the board.
func boardSources(t *testing.T, more ...boardSource) *sourcesBoard {
	t.Helper()

	set := newSourceSet(t.Context(), boardLineup(&designtest.TestedServer{Err: nil, Tests: 0}))
	admin := designtest.BoardSourceAdmin()

	for _, each := range more {
		set.add(each.src)
		admin.Listed = append(admin.Listed, each.acct)
	}

	set.tallied(sources.LocalKey, kindAlbums, designtest.LocalAlbums)
	set.tallied(designtest.JellyfinKey, kindAlbums, designtest.JellyfinAlbums)
	set.tallied(designtest.ServerKey, kindAlbums, designtest.ServerAlbums)

	log := zerolog.Nop()
	s := newSourcesView(set, admin, designtest.Run(t), &log)

	_, ok := s.Update(s.Open()())
	require.True(t, ok)

	s.Scan(true, designtest.ScanPercent)
	s.Watch(&watch.Status{Folders: nil, PollEvery: 0, Watching: true, Missing: false})
	s.Follow(designtest.ServerKey)

	return &sourcesBoard{set: set, view: s, admin: admin}
}

// youtubeBoardSource returns the YouTube source of the YouTube card boards, connected, with the
// account its details come from.
//
// Parameters:
//   - acct: the account, which says how the source reaches it.
//
// Returns:
//   - boardSource: the source and its account.
func youtubeBoardSource(acct accounts.Account) boardSource {
	return boardSource{
		src: roster.Source{
			Browser: nil, Searcher: &designtest.TestedServer{Err: nil, Tests: 0}, Err: nil, Key: boardYouTubeKey,
			Name: youtube.Name, Kind: accounts.KindYouTube, Host: youtubeHost, Status: accounts.StatusConnected, InSearch: true,
			PlaylistsOnly: true,
		},
		acct: acct,
	}
}

// youtubeSourcesBoard returns the Sources view the YouTube card board shows: the Sources board
// with the YouTube source of nick's Google account after Plex, connected and counting its 14
// playlists, and Navidrome focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesBoard: the board.
func youtubeSourcesBoard(t *testing.T) *sourcesBoard {
	t.Helper()

	board := boardSources(t, youtubeBoardSource(designtest.YouTubeGoogleAccount()))
	board.set.tallied(boardYouTubeKey, kindPlaylists, boardPlaylistCount)

	return board
}

// youtubeGoogleOffBoard returns the Sources view the kept Google sign-in board shows: the Sources
// board with a YouTube source after Plex that reads Brave's cookies and keeps a Google account's
// client and token with the account turned off, connected, with no playlists counted in this
// run, and Navidrome focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesBoard: the board.
func youtubeGoogleOffBoard(t *testing.T) *sourcesBoard {
	t.Helper()

	return boardSources(t, youtubeBoardSource(designtest.YouTubeGoogleOffAccount()))
}

// cardBadge returns the status the card of the source with key shows.
//
// Parameters:
//   - t: the test.
//   - s: the Sources view.
//   - key: the key of the source.
//
// Returns:
//   - sourcesview.Badge: the card's status.
func cardBadge(t *testing.T, s *sourcesview.State, key string) sourcesview.Badge {
	t.Helper()

	list := s.Sources()

	at := slices.IndexFunc(list, func(src sourcesview.Source) bool { return src.Key == key })
	require.GreaterOrEqual(t, at, 0, "the Sources view lists %s", key)

	return s.Badge(&list[at])
}
