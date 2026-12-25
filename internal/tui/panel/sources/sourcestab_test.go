// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// The sources that the Sources view lists in these tests.
const (
	// localName is the name of the local files.
	localName = "Local"
	// boardServerName is the name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
	// youtubeName is the name of the YouTube source the YouTube card boards list.
	youtubeName = "YouTube"
	// youtubeHost is the host of the YouTube source the YouTube card boards list.
	youtubeHost = "youtube.com"
	// mouseServerKey is the key of the server the mouse tests list after the local files.
	mouseServerKey = "server:1"
	// mouseServerName is the name of the server the mouse tests list after the local files.
	mouseServerName = "server 1"
)

// errUnreachable is a server that could not be reached.
var errUnreachable = errors.New("connection refused")

// TestCardSources covers the sources as the Sources view's cards know them, with each source's
// details and status, and the local files marked as local.
func TestCardSources(t *testing.T) {
	t.Parallel()

	server := &accountstest.TestedServer{Err: nil, Tests: 0}
	list := boardLineup(server)
	list[1].Status = source.StatusUnchecked
	list[2].Status = source.StatusOffline

	shown := active.NewSources(t.Context(), sourcelist.NewFollower(list)).ForTab(sourcelist.CountAlbums, nil, "").Sources()

	require.Len(t, shown, 4)
	require.NotNil(t, shown[2].Test, "the card tests the server as the source declares")

	_, err := shown[2].Test(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, server.Tests)

	shown[2].Test = nil
	assert.Equal(t, sourcecard.Source{
		Test: nil, Err: nil, Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic, Label: "Subsonic",
		Host: "", Status: source.StatusOffline, InSearch: true, Local: false,
	}, shown[2])
	assert.Nil(t, shown[0].Test, "the local files have nothing to test")
	assert.True(t, shown[0].Local)
	assert.Equal(t, source.StatusConnected, shown[0].Status)
	assert.Equal(t, source.StatusUnchecked, shown[1].Status)
	assert.Equal(t, source.StatusSignIn, shown[3].Status)
	require.ErrorIs(t, shown[3].Err, secrets.ErrNotFound)
}

// TestSourcesSourceSet covers the lineup the Sources view counts from and changes.
//
// The lineup returns the albums a listing counted. It returns the playlists of a source that keeps
// playlists alone, puts a source in search, and removes it. The outcome of a test sets a source's
// status.
func TestSourcesSourceSet(t *testing.T) {
	t.Parallel()

	follower := sourcelist.NewFollower(boardLineup(&accountstest.TestedServer{Err: nil, Tests: 0}))
	set := active.NewSources(t.Context(), follower)
	lineup := set.ForTab(sourcelist.CountAlbums, nil, "")
	lineup.Add(new(youtubeSource(&accountstest.TestedServer{Err: nil, Tests: 0})))
	follower.Tallied(accountstest.JellyfinKey, sourcelist.CountAlbums, accountstest.JellyfinAlbums)
	follower.Tallied(accountstest.YouTubeKey, sourcelist.CountPlaylists, accountstest.YouTubePlaylists)

	total, ok := lineup.Albums(accountstest.JellyfinKey)
	assert.True(t, ok)
	assert.Equal(t, accountstest.JellyfinAlbums, total)

	total, ok = lineup.Playlists(accountstest.YouTubeKey)
	assert.True(t, ok)
	assert.Equal(t, accountstest.YouTubePlaylists, total)

	_, ok = lineup.Playlists("nowhere:1")
	assert.False(t, ok, "a source the lineup does not hold counts nothing")

	lineup.MarkInSearch(accountstest.PlexKey, true)

	plex, _ := follower.ByKey(accountstest.PlexKey)
	assert.True(t, plex.InSearch)

	lineup.Noted(accountstest.JellyfinKey, fmt.Errorf("log in: %w", source.ErrSignIn))

	jellyfin, _ := follower.ByKey(accountstest.JellyfinKey)
	assert.Equal(t, source.StatusSignIn, jellyfin.Status)

	require.True(t, set.Activate(accountstest.PlexKey))
	assert.True(t, lineup.Drop(accountstest.PlexKey), "removing the active source switches it")

	_, ok = follower.ByKey(accountstest.PlexKey)
	assert.False(t, ok)
}

// TestSourcesTestStatus covers t setting the focused server's status from the outcome of its test.
// That is connected, offline, or sign in for a server that refused its credentials or could not be
// built.
//
// The card shows the status, which a Plex server words as not linked.
func TestSourcesTestStatus(t *testing.T) {
	t.Parallel()

	// tests lists each server and test outcome with the status it gives.
	tests := []struct {
		// err is what the server's test returns.
		err error
		// name names the case.
		name string
		// key is the key of the server.
		key string
		// want is the status the outcome gives.
		want source.Status
	}{
		{name: "connected", err: nil, key: designtest.ServerKey, want: source.StatusConnected},
		{name: "unreachable", err: errUnreachable, key: designtest.ServerKey, want: source.StatusOffline},
		{
			name: "refused", err: fmt.Errorf("log in: %w", source.ErrSignIn), key: accountstest.JellyfinKey,
			want: source.StatusSignIn,
		},
		{name: "not built", err: nil, key: accountstest.PlexKey, want: source.StatusSignIn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				srcs := boardLineup(&accountstest.TestedServer{Err: tt.err, Tests: 0})
				r := newSourcesRig(t, srcs, accountstest.NewSourceAdmin(), &accountstest.Accounts{})
				r.Press(panelview.TabSources.Key())

				server := sourceOf(t, srcs, tt.key)
				clickCard(t, r, server.Name)

				cmd := r.Update(r.Key(keymap.Test))
				require.NotNil(t, cmd)

				r.Run(cmd)
				assert.Equal(t, serverBadge(server.Kind, tt.want), cardBadge(t, r, server.Name))
			})
		})
	}
}

// TestSourcesReadAgain covers the Sources view reading where credentials are kept again once it is
// told of a change.
//
// A change to where credentials go reaches the view through the TUI's every view, and a change of
// the settings while the view is the open tab reads its details again too.
func TestSourcesReadAgain(t *testing.T) {
	t.Parallel()

	// tests lists each message that tells the TUI of a change.
	tests := []struct {
		msg  tea.Msg
		name string
	}{
		{name: "store", msg: ask.StoreChangedMsg{}},
		{name: "settings", msg: live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				admin := accountstest.NewSourceAdmin()
				admin.Setting = secrets.BackendKeyring

				r := rig.New(t, &rig.Config{
					Settings: nil, Sources: boardLineup(&accountstest.TestedServer{Err: nil, Tests: 0}),
					Options: func(opts *assembly.Options) { opts.Accounts, opts.Backend = admin, admin },
				})
				r.Size(120, 36)
				r.Press(panelview.TabSources.Key())

				before := r.Frame()
				admin.Setting = secrets.BackendFile

				r.Send(tt.msg)
				assert.NotEqual(t, before, r.Frame(), "the view reads where credentials are kept again")
			})
		})
	}
}

// TestSourcesTestBuiltServer covers t on a server built as at startup.
//
// The TUI checks the server as it lists it, and the test checks it again. Each sends the server
// itself one request, and its answer sets the status. The test also drops what the server keeps.
func TestSourcesTestBuiltServer(t *testing.T) {
	t.Parallel()

	// tests lists each answer of the server with the status it gives.
	tests := []struct {
		// err is the server's answer.
		err error
		// name names the case.
		name string
		// want is the status the answer gives.
		want source.Status
	}{
		{name: "answers", err: nil, want: source.StatusConnected},
		{name: "unreachable", err: errUnreachable, want: source.StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				server := sourcemocks.NewMockServer(t)
				server.EXPECT().Describe(mock.Anything).RunAndReturn(func(ctx context.Context) (string, error) {
					source.Answered(ctx)

					return "navidrome", tt.err
				}).Twice()
				server.EXPECT().Forget().Return().Once()
				server.EXPECT().Source().Return(nil).Once()
				server.EXPECT().Shelves().Return(source.Shelves{Genres: nil, Decades: nil}).Maybe()
				server.EXPECT().Orders().Return(source.Orders{}).Maybe()
				server.EXPECT().Stars().Return(nil).Maybe()

				acct := accounts.Account{ID: 3, Name: boardServerName, Kind: accounts.KindSubsonic, InSearch: true}
				conn := accountstest.Served(t, &acct, server, nil)

				// The local files come first, which makes the albums the TUI opens on theirs.
				srcs := []source.Connection{flowSources()[0], conn}
				r := newSourcesRig(t, srcs, accountstest.NewSourceAdmin(), nil)
				r.Press(panelview.TabSources.Key())
				clickCard(t, r, boardServerName)

				cmd := r.Update(r.Key(keymap.Test))
				require.NotNil(t, cmd)

				r.Run(cmd)
				assert.Equal(t, serverBadge(conn.Kind, tt.want), cardBadge(t, r, boardServerName))
			})
		})
	}
}

// TestOpenYouTubeEditKeptGoogle covers the Edit dialog of a YouTube source that uses only its
// browser's cookies.
//
// The dialog opens knowing the Google sign-in the source keeps and reads the client ID it keeps.
// For a source that keeps none, it reads nothing.
func TestOpenYouTubeEditKeptGoogle(t *testing.T) {
	t.Parallel()

	google := []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
	cookies := map[string]string{"mode": "cookies", "browser": "firefox"}

	for key, kept := range map[string]bool{"youtube:5": true, "youtube:6": false} {
		// The fakes serve a fake Google over the network, so they start outside the bubble.
		accts := accountstest.NewAccounts(t)
		adder := accountstest.NewYouTube(t, &source.Connection{
			Key: accountstest.YouTubeKey, Name: youtubeName, Kind: accounts.KindYouTube, Label: youtubeName,
			Host: youtubeHost, InSearch: true, Status: source.StatusUnchecked,
		})
		accts.YouTube = adder

		synctest.Test(t, func(t *testing.T) {
			src := ask.Source{Key: key, Name: youtubeName, URL: "", User: "", Method: ""}

			admin := accountstest.NewSourceAdmin()
			admin.Listed = []accounts.Account{
				{ID: 5, Kind: accounts.KindYouTube, Name: youtubeName, URL: links.Home, Extra: cookies, Fields: google},
				{ID: 6, Kind: accounts.KindYouTube, Name: "Other", URL: links.Home, Extra: cookies},
			}

			r := rig.New(t, &rig.Config{
				Settings: nil, Sources: flowSources(),
				Options: func(opts *assembly.Options) {
					opts.Accounts, opts.SignIn = admin, accts
					opts.YouTube = assembly.YouTubeTools{Probe: adder.Probe, Browsers: adder.Browsers}
				},
			})
			r.Size(120, 36)
			r.Press(panelview.TabSources.Key())
			require.NotContains(t, r.Frame(), "Edit "+youtubeName)

			r.Send(ask.EditSourceMsg{Kind: accounts.KindYouTube, Source: src})
			require.Contains(t, r.Frame(), "Edit "+youtubeName, "the Edit dialog opens")

			assert.Equal(t, kept, strings.Contains(adder.Called(), "client "+key), key)

			r.Press(keymap.Esc)
			assert.NotContains(t, r.Frame(), "Edit "+youtubeName)
		})
	}
}

// TestSourcesZones covers the mouse zones of the Sources view.
//
// A click focuses a card, and the wheel leaves the cursor on its card. A double-click and the
// card's button test the server. The border's Add source button asks to add a source.
func TestSourcesZones(t *testing.T) {
	t.Parallel()

	// The fakes serve fake services over the network, so they start outside the bubble.
	accts := accountstest.NewAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		tested := &accountstest.TestedServer{Err: nil, Tests: 0}
		r := newMouseRig(t, mouseSources(tested), accountstest.NewSourceAdmin(), accts)

		r.Click(r.Cell("SOURCES"))
		require.True(t, showsSources(r))

		// A card's details start two cells in, on the row below its top border.
		serverCol, serverRow := r.Cell("╭─ " + mouseServerName)
		r.ClickAlone(serverCol+2, serverRow+1)
		assert.Equal(t, []string{mouseServerName}, focusedCards(t, r))

		localCol, localRow := r.Cell("╭─ " + localName)
		r.Send(tea.MouseWheelMsg{X: localCol, Y: localRow, Button: tea.MouseWheelUp, Mod: 0})
		assert.Equal(t, []string{mouseServerName}, focusedCards(t, r), "the wheel leaves the cursor on its card")

		r.Send(tea.MouseWheelMsg{X: localCol, Y: localRow, Button: tea.MouseWheelDown, Mod: 0})
		r.ClickAlone(localCol, localRow)
		assert.Equal(t, []string{localName}, focusedCards(t, r))

		r.ClickAlone(serverCol, serverRow)
		r.Click(serverCol, serverRow)
		assert.Equal(t, 1, tested.Tests, "a double-click tests the server")

		r.ClickText(" " + caption.TestCopy + " ")
		assert.Equal(t, 2, tested.Tests, "the card's button tests the server")

		kinds := kind.Declared(accts)
		for _, kind := range kinds {
			require.NotContains(t, r.Frame(), "│ "+kind.Label)
		}

		r.ClickAlone(cellIn(t, r, "+ "+caption.AddSourceLabel, 1, layout.SidebarWidth))

		shown := r.Frame()
		for _, kind := range kinds {
			assert.Contains(t, shown, "│ "+kind.Label, "the panel's Add source button opens the add source menu")
		}
	})
}

// TestRemoveDialogZones covers the mouse zones of the remove dialog.
//
// The dialog keeps every click outside it from the zones under it and drops the wheel. Cancel
// closes it, and Remove removes the source.
func TestRemoveDialogZones(t *testing.T) {
	t.Parallel()

	// The fakes serve fake services over the network, so they start outside the bubble.
	accts := accountstest.NewAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		admin := accountstest.NewSourceAdmin()
		r := newMouseRig(t, mouseSources(&accountstest.TestedServer{Err: nil, Tests: 0}), admin, accts)
		removing := box.RemoveCopy + " " + mouseServerName

		r.Click(r.Cell("SOURCES"))

		col, row := r.Cell("╭─ " + mouseServerName)
		r.ClickAlone(col, row)
		r.Press(keymap.Remove)
		require.Contains(t, r.Frame(), removing)

		r.ClickText("◉ Albums")
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.True(t, showsSources(r), "the dialog keeps the click from the sidebar")
		assert.Equal(t, []string{mouseServerName}, focusedCards(t, r), "and the wheel from the cards")

		r.ClickText(" " + box.CancelCopy + " ")
		assert.NotContains(t, r.Frame(), removing)

		r.Press(keymap.Remove)

		_, buttons := r.Cell(" " + box.CancelCopy + " ")
		r.ClickAlone(cellIn(t, r, " "+box.RemoveCopy+" ", buttons, 0))
		assert.Equal(t, []string{mouseServerKey}, admin.Removed)
	})
}

// TestYouTubeCardButtons covers the buttons of the YouTube card of a Google account on the Sources view.
//
// Each button is a zone of its own. A click on Test, as t does, tests the source, and a click on
// Sign in, as enter does, asks to sign in to it.
func TestYouTubeCardButtons(t *testing.T) {
	t.Parallel()

	// The fakes serve fake services over the network, so they start outside the bubble.
	accts := accountstest.NewAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		tested := &accountstest.TestedServer{Err: nil, Tests: 0}
		admin := accountstest.NewSourceAdmin()
		admin.Listed = []accounts.Account{accountstest.YouTubeGoogleAccount()}

		srcs := append(mouseSources(&accountstest.TestedServer{Err: nil, Tests: 0}), youtubeSource(tested))
		r := newMouseRig(t, srcs, admin, accts)
		r.Press(panelview.TabSources.Key())

		_, top := r.Cell(youtubeName + " ─ " + youtubeName)

		// A card's buttons sit on the row two below its top border.
		signIn, row := cellIn(t, r, " "+caption.SignInCopy+" ", top+2, 0)
		test, _ := cellIn(t, r, " "+caption.TestCopy+" ", row, 0)
		assert.Equal(t, signIn-box.ButtonGap-canvas.Width(" "+caption.TestCopy+" "), test, "the buttons are two cells apart")

		r.ClickText("╭─ " + localName)
		require.Equal(t, []string{localName}, focusedCards(t, r))

		time.Sleep(rig.ClickApart)

		clicked := r.Update(tea.MouseClickMsg{X: signIn, Y: row, Button: tea.MouseLeft, Mod: 0})
		require.NotNil(t, clicked, "the click at %d,%d starts a command", signIn, row)
		assertSignIn(t, accountstest.YouTubeKey, clicked())
		r.Send(tea.MouseReleaseMsg{X: signIn, Y: row, Button: tea.MouseLeft, Mod: 0})
		assert.Equal(t, []string{youtubeName}, focusedCards(t, r), "the click focuses the card")

		enter := r.Update(r.Key(keymap.Enter))
		require.NotNil(t, enter)
		assertSignIn(t, accountstest.YouTubeKey, enter())

		for i, press := range []func() tea.Cmd{
			func() tea.Cmd {
				time.Sleep(rig.ClickApart)

				cmd := r.Update(tea.MouseClickMsg{X: test, Y: row, Button: tea.MouseLeft, Mod: 0})
				r.Send(tea.MouseReleaseMsg{X: test, Y: row, Button: tea.MouseLeft, Mod: 0})

				return cmd
			},
			func() tea.Cmd {
				return r.Update(r.Key(keymap.Test))
			},
		} {
			cmd := press()
			require.NotNil(t, cmd)

			r.Run(cmd)
			assert.Equal(t, i+1, tested.Tests, "the button tests the source")
			assert.Equal(t, serverBadge(accounts.KindYouTube, source.StatusConnected), cardBadge(t, r, youtubeName))
		}
	})
}

// TestYouTubeCardCountsListedPlaylists covers the YouTube card counting the playlists the
// Playlists view listed.
//
// It counts them as the sidebar does, and YouTube lists no albums to count.
func TestYouTubeCardCountsListedPlaylists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		nothing := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		lister := &playliststest.PlaylistLister{Listing: playliststest.YouTubePlaylistRows()[:3]}

		srcs := []source.Connection{
			{
				Browser: localAlbums(), Searcher: nothing, Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
				Status: source.StatusConnected, InSearch: true,
			},
			{
				Browser: rig.ListingBrowser(accountstest.YouTubeKey, 0, 0), Lists: lister, Editor: nil, Searcher: nothing,
				Key: accountstest.YouTubeKey, Name: youtubeName,
				Kind: accounts.KindYouTube, Label: youtubeName, Sorts: []catalog.AlbumSort{catalog.SortAdded},
				Status: source.StatusUnchecked, InSearch: true, PlaylistsOnly: true,
			},
		}

		r := newSourcesRig(t, srcs, accountstest.NewSourceAdmin(), nil)
		r.Press(panelview.TabPlaylists.Key())
		r.Press(panelview.TabSources.Key())

		assert.Contains(t, r.Frame(), "3 playlists")
	})
}

// boardLineup returns the sources that the Sources board lists.
//
// The local files, Jellyfin, and Navidrome are connected and in search, and Plex is out of search
// with its credentials missing. Jellyfin and Navidrome answer their tests through server, and the
// local files list no albums.
//
// Parameters:
//   - server: the searcher the servers test through.
//
// Returns:
//   - []source.Connection: the sources.
func boardLineup(server *accountstest.TestedServer) []source.Connection {
	return []source.Connection{
		{
			Browser: rig.ListingBrowser(source.LocalKey, 0, 0), Searcher: nil, Err: nil, Key: source.LocalKey,
			Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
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

// youtubeSource returns the YouTube source of the YouTube card boards.
//
// The source is connected, and lists playlists alone.
//
// Parameters:
//   - tested: the searcher the source tests through, which counts the tests.
//
// Returns:
//   - source.Connection: the source.
func youtubeSource(tested *accountstest.TestedServer) source.Connection {
	return source.Connection{
		Browser: nil, Searcher: tested, Test: tested.Test, Err: nil, Key: accountstest.YouTubeKey,
		Name: youtubeName, Kind: accounts.KindYouTube, Label: youtubeName, Host: youtubeHost,
		Status: source.StatusConnected, InSearch: true, PlaylistsOnly: true,
	}
}

// localAlbums returns a browser of the local files that lists the design albums and holds the
// album detail's tracks.
//
// Returns:
//   - *library.AlbumsBrowser: the browser.
func localAlbums() *library.AlbumsBrowser {
	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing, files.Tracks = library.BoardAlbums(), library.DetailTracks()

	return files
}

// mouseSources returns the sources of the mouse tests, the local files and server 1.
//
// The local files list the design albums in their local orders. Server 1 holds thirty albums, and
// both sources are connected.
//
// Parameters:
//   - tested: the searcher the server tests through, which counts the tests.
//
// Returns:
//   - []source.Connection: the sources.
func mouseSources(tested *accountstest.TestedServer) []source.Connection {
	srcs := rig.Over(localAlbums(), rig.ListingBrowser(mouseServerKey, 30, 30))

	srcs[0].Sorts, srcs[0].Status = index.NewConnection(nil).Sorts, source.StatusConnected
	srcs[1].Searcher, srcs[1].Test = tested, tested.Test
	srcs[1].Kind, srcs[1].Label, srcs[1].Status = accounts.KindSubsonic, "Subsonic", source.StatusConnected

	return srcs
}

// flowSources returns the local files and a server named Zed, both connected and listing nothing.
//
// Returns:
//   - []source.Connection: the sources.
func flowSources() []source.Connection {
	return []source.Connection{
		{
			Browser: rig.ListingBrowser(source.LocalKey, 0, 0), Searcher: nil, Err: nil, Key: source.LocalKey,
			Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: rig.ListingBrowser("zed:9", 0, 0), Searcher: nil, Err: nil, Key: "zed:9", Name: "Zed",
			Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
		},
	}
}

// sourceOf returns the source with a key, and fails the test when the sources have none.
//
// Parameters:
//   - t: the test.
//   - srcs: the sources.
//   - key: the key of the source.
//
// Returns:
//   - source.Connection: the source.
func sourceOf(t *testing.T, srcs []source.Connection, key string) source.Connection {
	t.Helper()

	for _, src := range srcs {
		if src.Key == key {
			return src
		}
	}

	require.Failf(t, "no source", "%q", key)

	return source.Connection{}
}

// newSourcesRig builds the TUI at 120x36 over a list of sources. The Sources view changes them
// through its accounts, and their add, sign-in, and Edit dialogs go to the dialogs' accounts.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test of the bubble.
//   - srcs: the sources the TUI lists.
//   - admin: the Sources view's accounts.
//   - accts: the accounts the dialogs sign in through, or nil for none.
//
// Returns:
//   - *rig.Rig: the rig.
func newSourcesRig(
	t *testing.T, srcs []source.Connection, admin *accountstest.SourceAdmin, accts *accountstest.Accounts,
) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Settings: nil, Sources: srcs,
		Options: func(opts *assembly.Options) {
			opts.Accounts = admin
			if accts != nil {
				opts.SignIn = accts
			}
		},
	})
	r.Size(120, 36)

	return r
}

// newMouseRig builds the TUI at 120x36 over a list of sources as newSourcesRig does and then plays
// the design state.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test of the bubble.
//   - srcs: the sources the TUI lists.
//   - admin: the Sources view's accounts.
//   - accts: the accounts the dialogs sign in through.
//
// Returns:
//   - *rig.Rig: the rig.
func newMouseRig(
	t *testing.T, srcs []source.Connection, admin *accountstest.SourceAdmin, accts *accountstest.Accounts,
) *rig.Rig {
	t.Helper()

	r := newSourcesRig(t, srcs, admin, accts)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// clickCard focuses the card of the source named name with a click on its details, two cells in on
// the row below its top border.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
func clickCard(t *testing.T, r *rig.Rig, name string) {
	t.Helper()

	col, row := r.Cell("╭─ " + name + " ─")
	r.ClickAlone(col+2, row+1)
	require.Equal(t, []string{name}, focusedCards(t, r))
}

// showsSources reports whether the header's breadcrumb shows the Sources view as the open view.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the Sources view is open.
func showsSources(r *rig.Rig) bool {
	return strings.Contains(r.Lines()[0], "gofi › "+sourcesview.Title)
}

// cellIn returns the cell where text first shows on a row from column from on.
//
// It fails the test when the text does not show there.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
//   - row: the row.
//   - from: the first column to look from.
//
// Returns:
//   - col: the column of the text's first cell.
//   - at: the row.
func cellIn(t *testing.T, r *rig.Rig, text string, row, from int) (col, at int) {
	t.Helper()

	runes := []rune(r.Lines()[row])

	for i := range runes {
		if col >= from && strings.HasPrefix(string(runes[i:]), text) {
			return col, row
		}

		col += canvas.Width(string(runes[i]))
	}

	require.Failf(t, "text not on the row", "%q from column %d in %q", text, from, string(runes))

	return 0, 0
}

// focusedCards returns the names of the cards the Sources view draws with the focused border, in
// display order.
//
// A card's top border starts right inside the panel's left border.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the names.
func focusedCards(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	pal := designtest.Palette(t)
	focus := designtest.SGR(pal.Style(theme.BorderFocus, theme.Background, false))
	rows, names := r.Rows(), []string(nil)

	for at, line := range r.Lines() {
		before, after, ok := strings.Cut(line, "│╭─ ")
		if !ok {
			continue
		}

		name, _, _ := strings.Cut(after, " ─")
		if designtest.CellStyle(t, rows[at], canvas.Width(before)+1) == focus {
			names = append(names, name)
		}
	}

	return names
}

// cardBadge returns the status the card of the source named name shows at the right of its top
// border, such as × offline.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - string: the mark and the word.
func cardBadge(t *testing.T, r *rig.Rig, name string) string {
	t.Helper()

	_, row := r.Cell("╭─ " + name + " ─")
	_, border, _ := strings.Cut(r.Lines()[row], "╭─ "+name+" ─")
	border, _, _ = strings.Cut(border, " ─╮")

	return border[strings.LastIndex(border, "─ ")+len("─ "):]
}

// serverBadge returns the status a server's card shows for a status.
//
// A Plex server that needs signing in again needs linking again.
//
// Parameters:
//   - kind: the server's kind.
//   - status: the status.
//
// Returns:
//   - string: the mark and the word.
func serverBadge(kind string, status source.Status) string {
	switch status {
	case source.StatusConnected:
		return style.GlyphStatus + " connected"
	case source.StatusOffline:
		return style.GlyphFailed + " " + sourcecard.OfflineCopy
	case source.StatusSignIn:
		if kind == accounts.KindPlex {
			return style.GlyphSignIn + " " + sourcecard.NotLinkedCopy
		}

		return style.GlyphSignIn + " " + sourcecard.SignInCopy
	default:
		return style.GlyphStatus + " not checked"
	}
}

// assertSignIn checks that a message requests the sign-in to the source with a key again, with the
// source's account.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//   - msg: the message.
func assertSignIn(t *testing.T, key string, msg tea.Msg) {
	t.Helper()

	asked, ok := msg.(ask.SignInSourceMsg)
	require.True(t, ok, "%T asks for no sign-in", msg)
	assert.Equal(t, key, asked.Source.Key)
}
