// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sourcesBoards returns how the rig builds the Sources boards:
//   - the Sources board, with Navidrome focused.
//   - the Sources board with the add menu open on Jellyfin.
//   - the Sources board with the help overlay over it.
//   - the Sources board with a right click on Navidrome's card to open its context menu.
//   - the Sources board with a YouTube card after Plex, of a Google account that is on and counts
//     its 14 playlists, or that is off with no playlists counted in this run.
//   - the Sources board with a SoundCloud card after Plex, whose test read nick's account and its
//     six playlists.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func sourcesBoards(board string) (boardBuild, bool) {
	switch board {
	case "sources-120x36":
		return sourcesTabBoard(), true
	case "sources-120x36-add-menu":
		return sourcesTabBoard(keymap.New), true
	case "help-overlay-120x36-sources":
		return sourcesTabBoard(keymap.Help), true
	case "sources-120x36-context-menu":
		return sourcesContextBoard, true
	case "sources-120x36-youtube":
		return cardBoard(youtubeCard(accountstest.YouTubeGoogleAccount()), "YouTube"), true
	case "sources-120x36-youtube-google-off":
		return cardBoard(youtubeCard(accountstest.YouTubeGoogleOffAccount()), ""), true
	case "sources-120x36-soundcloud":
		// The test of the SoundCloud card reads its account, and the focus goes back to Navidrome.
		return cardBoard(soundcloudCard(), "", keymap.Down, keymap.Down, keymap.Test, keymap.Up, keymap.Up), true
	default:
		return nil, false
	}
}

// sourcesContextBoard builds the Sources board with a right click on Navidrome's card, the one in
// focus, which opens its context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func sourcesContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := sourcesTabBoard()(t, board, width, height)
	r.RightClick(contextCol, sourcesContextRow)

	return r
}

// sourcesTabBoard returns the build of the Sources board, after which the keys are pressed.
//
// Its sources count their albums, with Navidrome focused, and the music folders ~/Music and
// /mnt/nas/music are being scanned and watched.
//
// Parameters:
//   - keys: the keys, such as n to open the add menu.
//
// Returns:
//   - boardBuild: the build.
func sourcesTabBoard(keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := showSources(t, board, width, height, designConfig(t, sourcesLineup()))
		r.Press(keys...)

		return r
	}
}

// cardBoard returns the build of the Sources board with one more source after Plex, whose card the
// board shows, after which the keys are pressed.
//
// Parameters:
//   - card: the source and its account.
//   - listed: the name of the source the Playlists view lists once, so its playlists are counted,
//     or "" for none.
//   - keys: the keys.
//
// Returns:
//   - boardBuild: the build.
func cardBoard(card boardSource, listed string, keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		cfg := designConfig(t, append(sourcesLineup(), card.src))
		cfg.Accounts.Listed = append(cfg.Accounts.Listed, card.acct)
		// A YouTube card shows the yt-dlp this finds. It starts no fake Google, which the bubble could
		// not wait on.
		cfg.SignIn.YouTube = &accountstest.YouTube{Tools: accountstest.BoardToolchain()}

		r := openSources(t, board, width, height, cfg)
		if listed != "" {
			// A click on the source's row opens the Playlists view on it, and one on Local makes the
			// local files active again.
			r.Click(r.Cell("● " + listed))
			r.Click(r.Cell("● " + localName))
		}

		showSourcesTab(r)
		r.Press(keys...)

		return r
	}
}

// youtubeCard returns the YouTube source of the YouTube card boards, connected, with its account.
//
// Its playlists are the account's 14.
//
// Parameters:
//   - acct: the account, which records the ways the source signs in.
//
// Returns:
//   - boardSource: the source and its account.
func youtubeCard(acct accounts.Account) boardSource {
	card := youtubeBoardSource(acct)
	src := designSource(&library.AlbumsBrowser{}, boardYouTubeKey, "YouTube", youtubeHost,
		[]catalog.AlbumSort{catalog.SortAdded}, source.StatusConnected)
	src.Searcher, src.Test, src.Kind, src.Label = card.src.Searcher, card.src.Test, card.src.Kind, card.src.Label
	src.Check, src.Lists, src.PlaylistsOnly = card.src.Check, youtubeBoardLister(), true
	card.src = src

	return card
}

// soundcloudCard returns the SoundCloud source of the SoundCloud card board, connected, with its
// account.
//
// Its test reads nick's account and its six playlists.
//
// Returns:
//   - boardSource: the source and its account.
func soundcloudCard() boardSource {
	plain := boardSoundCloudSource()
	tested := &accountstest.SummarizingServer{
		Account:   source.Tested{Limits: nil, User: boardSoundCloudUser, Playlists: boardSoundCloudPlaylists, Counted: true},
		Summaries: 0,
	}
	src := designSource(&library.AlbumsBrowser{}, boardSoundCloudKey, "SoundCloud", soundcloudHost,
		[]catalog.AlbumSort{catalog.SortAdded}, source.StatusConnected)
	src.Searcher, src.Check, src.Test = tested, tested.Check, tested.Test
	src.Kind, src.Label, src.PlaylistsOnly = plain.Kind, plain.Label, true

	return boardSource{src: src, acct: accountstest.SoundCloudAccount()}
}

// showSources builds the TUI over a config with the Sources board's sources, and shows it with
// Navidrome focused.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *rig.Rig: the TUI.
func showSources(t *testing.T, board string, width, height int, cfg *rig.Config) *rig.Rig {
	t.Helper()

	r := openSources(t, board, width, height, cfg)
	showSourcesTab(r)

	return r
}

// openSources builds the TUI over a config with the Sources board's sources and the music folders
// ~/Music and /mnt/nas/music.
//
// Each of the board's own four sources counts its albums, and any after them is not listed.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//   - cfg: what to build the TUI over.
//
// Returns:
//   - *rig.Rig: the TUI.
func openSources(t *testing.T, board string, width, height int, cfg *rig.Config) *rig.Rig {
	t.Helper()

	r := openBoard(t, board, width, height, cfg)
	_, err := r.Session.Settings.Set(t.Context(), settings.LocalPathsKey, accountstest.BoardSourceAdmin().Music)
	require.NoError(t, err)

	countSources(r, len(sourcesLineup()))

	return r
}

// showSourcesTab opens the Sources view while the music folders are being scanned and watched, and
// focuses Navidrome.
//
// Parameters:
//   - r: the TUI.
func showSourcesTab(r *rig.Rig) {
	r.Press(panelview.TabSources.Key())
	r.Send(ask.ScanProgressMsg{Percent: accountstest.ScanPercent, Running: true})
	r.Send(ask.WatchMsg{Status: source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true, Missing: false}})
	r.Press(keymap.Down, keymap.Down)
}

// sourcesLineup returns the sources that the Sources board lists.
//
// The local files, Jellyfin, and Navidrome are connected and in search, and list 1,046, 498, and
// 2,104 albums. Plex is out of search with its credentials missing. Jellyfin and Navidrome answer
// their tests.
//
// Returns:
//   - []source.Connection: the sources, in display order.
func sourcesLineup() []source.Connection {
	server := &accountstest.TestedServer{Err: nil, Tests: 0}
	srcs := designSources()

	jellyfin := designSource(rig.ListingBrowser(accountstest.JellyfinKey, accountstest.JellyfinAlbums,
		accountstest.JellyfinAlbums), accountstest.JellyfinKey, "Jellyfin", "", catalog.AlbumSorts(),
		source.StatusConnected)
	jellyfin.Searcher, jellyfin.Check, jellyfin.Test = server, server.Check, server.Test
	jellyfin.Kind, jellyfin.Label = accounts.KindJellyfin, "Jellyfin"

	navidrome := srcs[2]
	navidrome.Searcher, navidrome.Check, navidrome.Test = server, server.Check, server.Test
	navidrome.Kind, navidrome.Label = accounts.KindSubsonic, "Subsonic"
	navidrome.Host = ""

	plex := source.Connection{
		Player: source.Player{}, Browser: source.Unreachable{Err: nil}, Artists: nil, Tracks: nil, Lists: nil, Editor: nil,
		Searcher: source.Unreachable{Err: nil}, Link: nil, Art: nil, Avail: nil, Refresh: nil, Mirror: nil, Test: nil,
		Err: fmt.Errorf("connect Plex: %w: %w", source.ErrSignIn, secrets.ErrNotFound), Key: accountstest.PlexKey,
		Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Host: "", Sorts: nil, Status: source.StatusSignIn,
		InSearch: false, PlaylistsOnly: false,
	}

	local := srcs[0]
	local.Kind = source.LocalKey

	return []source.Connection{local, jellyfin, navidrome, plex}
}

// countSources lists each source but the last once through the source menu, and then the local
// files again, so the sidebar and the cards count their albums.
//
// Parameters:
//   - r: the TUI, with the local files active.
//   - sources: how many sources the TUI lists.
func countSources(r *rig.Rig, sources int) {
	for range sources - 2 {
		r.Press(keymap.SourceMenu, keymap.Down, keymap.Enter)
	}

	r.Press(keymap.SourceMenu)
	r.Press(repeat(keymap.Up, sources-2)...)
	r.Press(keymap.Enter)
}
