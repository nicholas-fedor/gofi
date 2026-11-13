// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// errUnreachable is a server that could not be reached.
var errUnreachable = errors.New("connection refused")

// TestCardSources covers the sources as the Sources view's cards know them: each source's
// details and status, and the local files marked as such.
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

// TestSourcesSourceSet covers the lineup as the Sources view counts from and changes it: the
// albums a listing counted, the playlists of a source that keeps playlists alone, a source put
// in search and removed, and the outcome of a test setting a source's status.
func TestSourcesSourceSet(t *testing.T) {
	t.Parallel()

	follower := sourcelist.NewFollower(boardLineup(&accountstest.TestedServer{Err: nil, Tests: 0}))
	set := active.NewSources(t.Context(), follower)
	set.Add(new(youtubeBoardSource(accountstest.YouTubeGoogleAccount()).src))
	follower.Tallied(accountstest.JellyfinKey, sourcelist.CountAlbums, accountstest.JellyfinAlbums)
	follower.Tallied(boardYouTubeKey, sourcelist.CountPlaylists, boardPlaylistCount)

	lineup := set.ForTab(sourcelist.CountAlbums, nil, "")

	total, ok := lineup.Albums(accountstest.JellyfinKey)
	assert.True(t, ok)
	assert.Equal(t, accountstest.JellyfinAlbums, total)

	total, ok = lineup.Playlists(boardYouTubeKey)
	assert.True(t, ok)
	assert.Equal(t, boardPlaylistCount, total)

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

// TestSourcesTestStatus covers t setting the focused server's status from the outcome of its
// test: connected, offline, or sign in for a server that refused its credentials or could not be
// built.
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

			s, set, _, _ := loggedSources(t, boardLineup(&accountstest.TestedServer{Err: tt.err, Tests: 0}))

			cmd := s.Test(tt.key)
			require.NotNil(t, cmd)

			_, ok := s.Update(cmd())
			require.True(t, ok)

			got, ok := set.ByKey(tt.key)
			require.True(t, ok)
			assert.Equal(t, tt.want, got.Status)
		})
	}
}

// TestSourcesTestBuiltServer covers t on a server built as at startup: the test asks the
// server itself, once, and its answer sets the status.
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

			server := sourcemocks.NewMockServer(t)
			server.EXPECT().Describe(mock.Anything).Return("navidrome", tt.err).Once()
			server.EXPECT().Source().Return(nil).Once()

			acct := accounts.Account{ID: 3, Name: boardServerName, Kind: accounts.KindSubsonic, InSearch: true}
			conn := accountstest.Served(t, &acct, server, nil)

			s, set, _, _ := loggedSources(t, []source.Connection{conn})

			cmd, taken := s.Key("t", "")
			require.True(t, taken)
			require.NotNil(t, cmd)

			_, ok := s.Update(cmd())
			require.True(t, ok)

			src, ok := set.ByKey(conn.Key)
			require.True(t, ok)
			assert.Equal(t, tt.want, src.Status)
		})
	}
}

// TestOpenYouTubeEditKeptGoogle covers the Edit dialog of a YouTube source that uses only its
// browser's cookies. The dialog opens knowing the Google sign-in the source keeps and reads the
// client ID it keeps. For a source that keeps none, it reads nothing.
func TestOpenYouTubeEditKeptGoogle(t *testing.T) {
	t.Parallel()

	google := []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
	cookies := map[string]string{"mode": "cookies", "browser": "firefox"}

	for key, kept := range map[string]bool{"youtube:5": true, "youtube:6": false} {
		rig := newFlowRig(t, false)
		adder := newFakeYouTube(t)
		src := ask.Source{Key: key, Name: "YouTube", URL: "", User: "", Method: ""}

		useYouTube(&rig.model.opts, rig.accts, adder)
		rig.admin.Listed = []accounts.Account{
			{ID: 5, Kind: accounts.KindYouTube, Name: "YouTube", URL: links.Home, Extra: cookies, Fields: google},
			{ID: 6, Kind: accounts.KindYouTube, Name: "Other", URL: links.Home, Extra: cookies},
		}
		rig.send(t, rig.model.view.sources.Open()())

		cmd := openFlow(t, rig.model, ask.EditSourceMsg{Kind: accountdialog.YouTube().Name, Source: src})
		require.NotNil(t, cmd)

		_, open := rig.model.view.dialog.(*accountdialog.Dialog)
		require.True(t, open)

		batch, isBatch := cmd().(tea.BatchMsg)
		require.True(t, isBatch)

		for _, each := range batch {
			each()
		}

		assert.Equal(t, kept, strings.Contains(adder.Called(), "client "+key), key)

		rig.model.closeDialog()
	}
}

// TestSourcesZones covers the Sources view. A click focuses a card. A double-click and the card's
// button test the server. The border's Add source button asks to add a source.
func TestSourcesZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "SOURCES", 0)
	require.Equal(t, panelview.TabSources, r.m.view.tab)

	// A card's details start two cells in, on the row below its top border.
	serverCol, serverRow := r.cellOf(t, "╭─ server 1", 0)
	r.click(t, serverCol+2, serverRow+1)
	assert.Equal(t, 1, r.m.view.sources.Cursor())

	localCol, localRow := r.cellOf(t, "╭─ Local", 0)
	r.wheel(t, localCol, localRow, tea.MouseWheelUp)
	assert.Zero(t, r.m.view.sources.Cursor(), "the wheel moves between the cards")

	r.wheel(t, localCol, localRow, tea.MouseWheelDown)
	r.click(t, localCol, localRow)
	assert.Zero(t, r.m.view.sources.Cursor())

	r.doubleClick(t, serverCol, serverRow)
	assert.Equal(t, 1, r.tested.Tests, "a double-click tests the server")

	r.clickText(t, " "+caption.TestCopy+" ", 0)
	assert.Equal(t, 2, r.tested.Tests, "the card's button tests the server")

	col, row := r.cellIn(t, "+ "+caption.AddSourceLabel, 1, layout.SidebarWidth)
	r.click(t, col, row)
	assert.True(t, r.m.view.sources.MenuOpen(), "the panel's Add source button opens the add source menu")
}

// TestRemoveDialogZones covers the remove dialog. It keeps every click outside it from the zones
// under it and drops the wheel. Cancel closes it, and Remove removes the source.
func TestRemoveDialogZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "SOURCES", 0)

	col, row := r.cellOf(t, "╭─ server 1", 0)
	r.click(t, col, row)
	drain(t, r.m, send(r.m, keyRune('x')))
	require.True(t, r.m.view.sources.Removing())

	r.clickText(t, "◉ Albums", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, panelview.TabSources, r.m.view.tab, "the dialog keeps the click from the sidebar")
	assert.Equal(t, 1, r.m.view.sources.Cursor(), "and the wheel from the cards")

	r.clickText(t, " "+box.CancelCopy+" ", 0)
	assert.False(t, r.m.view.sources.Removing())

	drain(t, r.m, send(r.m, keyRune('x')))

	_, buttons := r.cellOf(t, " "+box.CancelCopy+" ", 0)
	col, row = r.cellIn(t, " "+box.RemoveCopy+" ", buttons, 0)
	r.click(t, col, row)
	assert.Equal(t, []string{"server:1"}, r.admin.Removed)
}

// TestYouTubeCardButtons covers the YouTube card of a Google account on the Sources view. Each of
// its buttons is a zone of its own. A click on Test tests the source. A click on Sign in and enter
// ask to sign in to it. t tests it.
func TestYouTubeCardButtons(t *testing.T) {
	t.Parallel()

	rig := newMouseRig(t, 120, 36)
	rig.m.lineup.Add(new(youtubeBoardSource(accountstest.YouTubeGoogleAccount()).src))
	rig.admin.Listed = []accounts.Account{accountstest.YouTubeGoogleAccount()}

	pressAndLoad(t, rig.m, tabPress(panelview.TabSources))

	sources := rig.m.view.sources
	rig.m.keepZones()

	at := slices.IndexFunc(sources.Sources(), func(src sourcecard.Source) bool { return src.Key == boardYouTubeKey })
	require.GreaterOrEqual(t, at, 0)

	_, top := rig.cellOf(t, "YouTube ─ YouTube", fullTop)

	// A card's buttons sit on the row two below its top border.
	signIn, row := rig.cellIn(t, " "+caption.SignInCopy+" ", top+2, 0)
	test, _ := rig.cellIn(t, " "+caption.TestCopy+" ", row, 0)
	assert.Equal(t, sourcesview.ButtonZone{Label: caption.SignInCopy, Index: at}, rig.tagAt(signIn, row))
	assert.Equal(t, sourcesview.ButtonZone{Label: caption.TestCopy, Index: at}, rig.tagAt(test, row))
	assert.Equal(t, signIn-box.ButtonGap-canvas.Width(" "+caption.TestCopy+" "), test, "the buttons are two cells apart")

	sources.Click(sourcesview.CardZone{Index: 0})

	clicked := rig.clickMsg(t, signIn, row)
	assertSignIn(t, boardYouTubeKey, clicked)
	assert.Equal(t, at, sources.Cursor(), "the click focuses the card")

	enter, handled := sources.Key(keymap.Enter, "")
	require.True(t, handled)
	require.NotNil(t, enter)
	assertSignIn(t, boardYouTubeKey, enter())

	for _, press := range []func() tea.Cmd{
		func() tea.Cmd {
			cmd, _ := sources.Click(sourcesview.ButtonZone{Label: caption.TestCopy, Index: at})

			return cmd
		},
		func() tea.Cmd {
			cmd, _ := sources.Key("t", "")

			return cmd
		},
	} {
		cmd := press()
		require.NotNil(t, cmd)

		_, landed := sources.Update(cmd())
		assert.True(t, landed, "the button tests the source")
	}
}

// TestYouTubeCardCountsListedPlaylists covers the YouTube card counting the playlists the
// Playlists view listed, as the sidebar does, since YouTube lists no albums to count.
func TestYouTubeCardCountsListedPlaylists(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())
	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))

	pal := designtest.Palette(t)
	cv := canvas.New(120, 36, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 36}

	m.view.sources.Draw(cv, &area, nil, pal)
	assert.Contains(t, cv.Plain(), "3 playlists")
}

// assertSignIn checks that msg asks for the sign-in to the source with key again, with the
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
