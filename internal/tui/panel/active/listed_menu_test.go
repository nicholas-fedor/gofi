// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// errRefused is the failure of a server that refuses the connection.
var errRefused = errors.New("refused")

// TestMenuKeys covers the keys of the source menu:
//   - ctrl+s opens it on the active source.
//   - the movement keys move its cursor within the sources.
//   - esc and ctrl+s close it without a switch.
//
// A switch would list the source it makes active. The browsers recorded only the queries from
// before, which shows that the source is the same.
func TestMenuKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, browsers := menuModel(t)
		asked := queriesOf(browsers)

		assert.Equal(t, "ctrl+s", ctrlKey('s').String())

		r.Send(ctrlKey('s'))
		require.NotEmpty(t, menuRows(r))

		for _, name := range []string{localName, "server 1", "server 2"} {
			assert.Contains(t, r.Frame(), name)
		}

		// The cursor goes down to the last source and stays there. Then it comes back up past the first.
		r.Press("j", "down", "j", "k", "up", "k")
		r.Press("enter")

		assert.Equal(t, asked, queriesOf(browsers), "the cursor is back on the active source, which enter keeps")

		r.Send(ctrlKey('s'))

		r.Press("esc")
		assert.Empty(t, menuRows(r), "esc closes the menu")

		r.Send(ctrlKey('s'))
		r.Press("j")
		r.Send(ctrlKey('s'))
		assert.Empty(t, menuRows(r), "ctrl+s closes the menu")

		assert.Equal(t, asked, queriesOf(browsers), "closing switches nothing")
		assert.Contains(t, r.Frame(), localName+" ▾")
	})
}

// TestMenuSelect covers enter making the source under the cursor active.
//
// The menu closes and the new source lists from its first album, which takes the cursor, without
// the source between being asked. Enter on the active source only closes the menu, and lists
// nothing again.
func TestMenuSelect(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, browsers := menuModel(t)
		first := firstRow(r)

		r.Click(3, first+7)
		require.Equal(t, []int{first + 7}, cursorRows(t, r))

		r.Send(ctrlKey('s'))
		r.Press("j", "j", "enter")

		assert.Empty(t, menuRows(r))
		assert.Contains(t, r.Frame(), "server 2 ▾")
		assert.Equal(t, []int{first}, cursorRows(t, r))
		assert.Empty(t, browsers[1].Queries, "the source between is not asked")
		assert.Equal(t, []int{0}, browsers[2].Offsets())

		// The listing holds 20 albums and no more.
		assert.Contains(t, r.Frame(), "Albums 20 ")
		assert.Contains(t, r.Frame(), " of 20 ─")

		asked := queriesOf(browsers)

		r.Send(ctrlKey('s'))
		assert.Equal(t, "server 2", menuCursor(t, r), "the cursor opens on the new source")

		r.Press("enter")
		assert.Empty(t, menuRows(r))

		assert.Equal(t, asked, queriesOf(browsers), "choosing the active source keeps its listing")
	})
}

// TestMenuTakesKeys covers the open menu taking every key press.
//
// List, tab, source, and playback keys do nothing, ctrl+r does not refresh, and the quit keys still quit.
// The controller mock has no expectations, so a key that made a controller call would fail the test.
func TestMenuTakesKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, browsers := menuModel(t)
		first := firstRow(r)
		asked := queriesOf(browsers)

		r.Send(ctrlKey('s'))

		for _, key := range []tea.KeyPressMsg{
			r.Key("]"), r.Key("["), r.Key("3"), r.Key("G"), r.Key("a"), r.Key("n"),
			r.Key("space"),
			ctrlKey('r'),
		} {
			assert.Nil(t, delivered(r, key), key.String())
		}

		assert.NotEmpty(t, menuRows(r))
		assert.Contains(t, r.Frame(), "gofi › Albums")
		assert.Equal(t, []int{first}, cursorRows(t, r))
		assert.Len(t, browsers[0].Queries, 1, "nothing was asked again")
		assert.Equal(t, asked, queriesOf(browsers))

		assert.Equal(t, tea.QuitMsg{}, delivered(r, r.Key("q")))
		assert.Equal(t, tea.QuitMsg{}, delivered(r, ctrlKey('c')))
	})
}

// TestMenuOpensOnBrowseTabs covers ctrl+s opening the menu on the Albums, Artists, and Tracks tabs.
//
// Those tabs' parts have a source picker. ctrl+s does nothing on another tab or in the mini player. A resize out
// of the compact layout closes the open menu, which only that layout draws.
//
// A resize back into the compact layout keeps an open menu. The test reads the frame there to
// learn whether the menu was still open in the mini player.
func TestMenuOpensOnBrowseTabs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := menuModel(t)

		r.Press("5")
		r.Send(ctrlKey('s'))
		assert.Empty(t, menuRows(r), "the Queue tab has no source picker")

		// The compact layout has no sidebar, so only the open menu shows the second server's name.
		for _, key := range []string{"1", "3"} {
			r.Press(key)
			r.Send(ctrlKey('s'))
			assert.NotEmpty(t, menuRows(r), "tab %s", key)
			assert.Contains(t, r.Frame(), "server 2", "tab %s draws the menu", key)

			r.Press("esc")
			require.Empty(t, menuRows(r))
		}

		r.Press("2")
		r.Send(ctrlKey('s'))
		require.NotEmpty(t, menuRows(r))

		r.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
		r.Size(80, 24)
		assert.Empty(t, menuRows(r), "the mini player draws no menu")

		r.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
		r.Send(ctrlKey('s'))
		r.Size(80, 24)
		assert.Empty(t, menuRows(r))
	})
}

// TestMenuLiveUpdates covers the open menu showing statuses and counts as they change.
//
// A server that fails its first page reads offline, and shows its count once its listing tells its total. The
// local files show their count from the start.
//
// A connected source's mark shows in the success color and a source not checked yet in the dim
// text, except on the menu's cursor, which draws its row in the selection's colors.
func TestMenuLiveUpdates(t *testing.T) {
	t.Parallel()

	// The refused credentials warn of the server, and the warning's timer runs on the bubble's
	// clock as the commands run.
	synctest.Test(t, func(t *testing.T) {
		r, browsers := menuModel(t)
		browsers[1].Err = fmt.Errorf("albums: %w", source.ErrSignIn)

		r.Send(ctrlKey('s'))
		r.Press("j", "enter")
		r.Send(ctrlKey('s'))

		// The menu is as wide as its widest entry, and each count is at its right edge.
		want := []string{"● Local          40", "▲ server 1  sign in", "● server 2"}

		assert.Equal(t, want, menuRows(r))
		assert.Equal(t, markStyle(t, theme.Success), menuMarkStyle(t, r, localName))
		assert.Equal(t, markStyle(t, theme.TextDim), menuMarkStyle(t, r, "server 2"))
		assert.Contains(t, r.Frame(), "▲ server 1  sign in")

		browsers[1].Err = fmt.Errorf("albums: %w", errRefused)
		r.Send(panelview.RefreshMsg{})

		want[1] = "× server 1  offline"
		assert.Equal(t, want, menuRows(r), "a later outcome shows while the menu is open")
		assert.Equal(t, markStyle(t, theme.Success), menuMarkStyle(t, r, localName))
		assert.Equal(t, markStyle(t, theme.TextDim), menuMarkStyle(t, r, "server 2"))
		assert.Contains(t, r.Frame(), "× server 1  offline")

		browsers[1].Err = nil
		r.Send(panelview.RefreshMsg{})

		want[0], want[1] = "● Local        40", "● server 1     30"
		assert.Equal(t, want, menuRows(r))
		assert.Equal(t, markStyle(t, theme.Success), menuMarkStyle(t, r, localName))
		assert.Equal(t, markStyle(t, theme.TextDim), menuMarkStyle(t, r, "server 2"))
		assert.Contains(t, r.Frame(), "● server 1     30", "a count takes the cells of 1,046")

		// The cursor moves off the server, which shows its mark in its status's color.
		r.Press("k")
		assert.Equal(t, markStyle(t, theme.Success), menuMarkStyle(t, r, "server 1"))
	})
}

// ctrlKey builds the key press for ctrl and a letter.
//
// Parameters:
//   - r: the letter.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

// menuModel builds the TUI at 80x24 over the local files and two servers, with the local files' first page
// loaded.
//
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the TUI.
//   - []*library.AlbumsBrowser: the browsers of the local files and the two servers, in display
//     order.
func menuModel(t *testing.T) (*rig.Rig, []*library.AlbumsBrowser) {
	t.Helper()

	browsers := []*library.AlbumsBrowser{
		rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30),
		rig.ListingBrowser("server:2", 20, 20),
	}

	r := rig.New(t, &rig.Config{
		Settings: nil, Options: nil, Sources: rig.Over(browsers[0], browsers[1], browsers[2]),
	})
	r.Size(80, 24)

	return r, browsers
}

// queriesOf returns a copy of the album queries each browser recorded, in display order.
//
// Parameters:
//   - browsers: the browsers.
//
// Returns:
//   - [][]catalog.AlbumQuery: the queries of each.
func queriesOf(browsers []*library.AlbumsBrowser) [][]catalog.AlbumQuery {
	all := make([][]catalog.AlbumQuery, 0, len(browsers))
	for _, browser := range browsers {
		all = append(all, slices.Clone(browser.Queries))
	}

	return all
}

// delivered hands the TUI a key press and returns the message the command it starts delivers,
// without handing that message back to the TUI.
//
// Parameters:
//   - r: the TUI.
//   - key: the key press.
//
// Returns:
//   - tea.Msg: the message, or nil when the key starts no command or its command delivers none.
func delivered(r *rig.Rig, key tea.KeyPressMsg) tea.Msg {
	cmd := r.Update(key)
	if cmd == nil {
		return nil
	}

	return cmd()
}
