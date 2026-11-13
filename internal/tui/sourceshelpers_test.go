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

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sourcesBoard is a Sources view as a board shows it, with the lineup its cards show and
// the admin that read their details.
type sourcesBoard struct {
	// set holds the sources.
	set *sourcelist.Follower
	// view is the Sources view.
	view *sourcesview.State
	// admin is the admin the view reads its details from.
	admin *accountstest.SourceAdmin
}

// boardSource is a source that joins the Sources board's, with the account its details come
// from.
type boardSource struct {
	// src is the source.
	src source.Connection
	// acct is its account.
	acct accounts.Account
}

// The fake stands in for a connected server's searcher.
var _ source.Searcher = (*accountstest.TestedServer)(nil)

// show puts the board's Sources view on the Sources tab of vw, with the sidebar listing its
// sources.
//
// Parameters:
//   - vw: the TUI state.
func (b *sourcesBoard) show(vw *view) {
	vw.tab, vw.sources, vw.lineup = panelview.TabSources, b.view, b.set.SidebarChoices(sourcelist.CountAlbums)
	vw.register(panelview.TabSources, b.view)
}

// sourcesViewOf returns the Sources view of a lineup, over admin, as the TUI builds it. Its calls
// run at once under the test's context, and its failures go to log.
//
// Parameters:
//   - t: the test.
//   - set: the sources.
//   - admin: the accounts, where credentials are kept and the music folders.
//   - log: where the failures go.
//
// Returns:
//   - *sourcesview.State: the view.
func sourcesViewOf(t *testing.T, set *sourcelist.Follower, admin sourceAdmin, log *zerolog.Logger) *sourcesview.State {
	t.Helper()

	return sourcesview.New(&panelview.Runtime{
		Ctx: t.Context(), Run: designtest.Run(t), Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil,
		State: nil, Gone: nil, Now: nil,
	}, sourcesview.Deps{
		Lineup: active.NewSources(t.Context(), set).ForTab(sourcelist.CountAlbums, nil, ""), Accounts: admin, Backend: admin, Folders: admin, Log: log,
		Kinds: addKinds(accountstest.NewAccounts(t)),
	})
}

// testSources returns the Sources view of list with an admin that answers nothing. Its calls run at
// once under the test's context, and its failures are logged nowhere.
func testSources(t *testing.T, list []source.Connection) *sourcesview.State {
	t.Helper()

	log := zerolog.Nop()

	return sourcesViewOf(t, sourcelist.NewFollower(list), accountstest.NewSourceAdmin(), &log)
}

// loggedSources returns the Sources view of list with an admin that answers nothing, whose calls
// run at once under the test's context. It also returns the sources the view shows, the admin and
// the buffer its failures are logged to.
func loggedSources(
	t *testing.T, list []source.Connection,
) (*sourcesview.State, *sourcelist.Follower, *accountstest.SourceAdmin, *bytes.Buffer) {
	t.Helper()

	admin := accountstest.NewSourceAdmin()

	var out bytes.Buffer

	log := zerolog.New(&out)
	set := sourcelist.NewFollower(list)

	return sourcesViewOf(t, set, admin, &log), set, admin, &out
}

// boardLineup returns the sources the Sources board lists. The local files, Jellyfin and Navidrome
// are connected and in search. Plex is out of search with its credentials missing. Jellyfin and
// Navidrome answer their tests through server.
func boardLineup(server *accountstest.TestedServer) []source.Connection {
	return []source.Connection{
		{
			Browser: nil, Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
			Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Test: server.Test, Err: nil, Key: accountstest.JellyfinKey, Name: "Jellyfin",
			Kind: accounts.KindJellyfin, Label: "Jellyfin", Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Test: server.Test, Err: nil, Key: designtest.ServerKey, Name: boardServerName,
			Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: source.Unreachable{Err: nil}, Searcher: source.Unreachable{Err: nil},
			Err: fmt.Errorf("connect Plex: %w: %w", source.ErrSignIn, secrets.ErrNotFound), Key: accountstest.PlexKey,
			Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusSignIn, InSearch: false,
		},
	}
}

// boardSources returns the Sources view of the Sources board, with more sources joining its own in
// display order. The admin reads their accounts too. The view holds the board's sources with their
// album counts and the details the admin reads. The music folders are being scanned and watched,
// and Navidrome is focused.
//
// Parameters:
//   - t: the test.
//   - more: the sources that join the board's, each with its account, or none.
//
// Returns:
//   - *sourcesBoard: the board.
func boardSources(t *testing.T, more ...boardSource) *sourcesBoard {
	t.Helper()

	set := sourcelist.NewFollower(boardLineup(&accountstest.TestedServer{Err: nil, Tests: 0}))
	admin := accountstest.BoardSourceAdmin()

	for _, each := range more {
		set.Add(&each.src)
		admin.Listed = append(admin.Listed, each.acct)
	}

	set.Tallied(source.LocalKey, sourcelist.CountAlbums, accountstest.LocalAlbums)
	set.Tallied(accountstest.JellyfinKey, sourcelist.CountAlbums, accountstest.JellyfinAlbums)
	set.Tallied(designtest.ServerKey, sourcelist.CountAlbums, accountstest.ServerAlbums)

	log := zerolog.Nop()
	s := sourcesViewOf(t, set, admin, &log)

	_, ok := s.Update(s.Open()())
	require.True(t, ok)

	s.Scan(true, accountstest.ScanPercent)
	s.Watch(&source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true, Missing: false})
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
	tested := &accountstest.TestedServer{Err: nil, Tests: 0}

	return boardSource{
		src: source.Connection{
			Browser: nil, Searcher: tested, Test: tested.Test, Err: nil, Key: boardYouTubeKey,
			Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Host: youtubeHost, Status: source.StatusConnected, InSearch: true,
			PlaylistsOnly: true,
		},
		acct: acct,
	}
}

// youtubeSourcesBoard returns the Sources view the YouTube card board shows. It is the Sources
// board with the YouTube source of nick's Google account after Plex, connected and counting its 14
// playlists. Navidrome is focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesBoard: the board.
func youtubeSourcesBoard(t *testing.T) *sourcesBoard {
	t.Helper()

	board := boardSources(t, youtubeBoardSource(accountstest.YouTubeGoogleAccount()))
	board.set.Tallied(boardYouTubeKey, sourcelist.CountPlaylists, boardPlaylistCount)

	return board
}

// youtubeGoogleOffBoard returns the Sources view the kept Google sign-in board shows. It is the
// Sources board with a YouTube source after Plex that reads Brave's cookies. The source keeps a
// Google account's client and token with the account turned off. It is connected, with no playlists
// counted in this run. Navidrome is focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *sourcesBoard: the board.
func youtubeGoogleOffBoard(t *testing.T) *sourcesBoard {
	t.Helper()

	return boardSources(t, youtubeBoardSource(accountstest.YouTubeGoogleOffAccount()))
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
func cardBadge(t *testing.T, s *sourcesview.State, key string) sourcecard.Badge {
	t.Helper()

	list := s.Sources()

	at := slices.IndexFunc(list, func(src sourcecard.Source) bool { return src.Key == key })
	require.GreaterOrEqual(t, at, 0, "the Sources view lists %s", key)

	return s.Badge(&list[at])
}
