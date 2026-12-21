// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestSourcesClick covers clicks on the view's zones:
//   - a click on a card focuses it.
//   - a click on a card's button focuses the card and presses the button.
//   - the zones that are not the view's are left to the caller.
func TestSourcesClick(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.Click(cardZone{Index: 2})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.cursor)

	cmd, ok = s.Click(buttonZone{Label: caption.SignInCopy, Index: 3})
	assert.True(t, ok)
	require.NotNil(t, cmd)
	assertSignIn(t, accounts.PlexKey, cmd())
	assert.Equal(t, 3, s.cursor, "the click focuses the card")

	cmd, ok = s.Click(buttonZone{Label: caption.TestCopy, Index: 1})
	assert.True(t, ok)
	landed(t, s, cmd)
	assert.Equal(t, 1, server.Tests)

	_, ok = s.Click("elsewhere")
	assert.False(t, ok)
}

// TestSourcesContext covers a right click on a card or its button focusing the card and giving the
// source's name with the card's buttons as entries and then the search entry:
//   - the local files' card offers Edit… and Leave out of search.
//   - a server's card offers Test, Edit…, and Remove…, and ends with Copy address, for the address
//     the server's account holds.
//   - Plex. It waits to be linked and offers Sign in…, which requests the sign-in, and Include in
//     search.
//
// While the remove question or the add menu shows, a right click gives no menu.
func TestSourcesContext(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
	s.details.servers = map[string]serverAccount{
		designtest.ServerKey: {URL: "https://music.home.lan", User: "nick", Method: ""},
	}

	edit := menu.ContextItem{Ask: nil, Label: caption.EditLabel, Key: keymap.Edit}
	remove := menu.ContextItem{Ask: nil, Label: caption.RemoveAskLabel, Key: keymap.Remove}
	leave := menu.ContextItem{Ask: nil, Label: caption.LeaveOutOfSearchLabel, Key: keymap.InSearch}
	include := menu.ContextItem{Ask: nil, Label: caption.IncludeInSearchLabel, Key: keymap.InSearch}

	// tests lists the zones right clicked, the card each focuses, and the entries it gives.
	tests := []struct {
		tag  any
		name string
		want []menu.ContextItem
		card int
	}{
		{cardZone{Index: 0}, "the local files", []menu.ContextItem{edit, leave}, 0},
		{cardZone{Index: 2}, "a server", []menu.ContextItem{
			{Ask: nil, Label: caption.TestCopy, Key: keymap.Test},
			edit, remove, leave,
			{Ask: ask.CopyMsg{Text: "https://music.home.lan"}, Label: caption.CopyAddressLabel, Key: ""},
		}, 2},
		{buttonZone{Label: editButtonCopy, Index: 3}, "Plex, waiting to be linked", []menu.ContextItem{
			{Ask: ask.AgainMsg{Key: accounts.PlexKey}, Label: caption.SignInLabel, Key: ""}, edit, remove, include,
		}, 3},
	}

	for _, tt := range tests {
		own, cmd, ok := s.Context(tt.tag)
		require.True(t, ok, tt.name)
		assert.Nil(t, cmd, tt.name)
		assert.Equal(t, tt.card, s.cursor, tt.name)
		assert.Equal(t, s.deps.Lineup.Sources()[tt.card].Name, own.Title, tt.name)
		assert.Equal(t, tt.want, own.Entries, tt.name)
	}

	_, _, ok := s.Context(addZone{})
	assert.False(t, ok, "the add button")

	_, _ = s.Key(keymap.Remove, "")
	_, _, ok = s.Context(cardZone{Index: 1})
	assert.False(t, ok, "the remove question shows")
}

// TestSourcesRemoveClick covers the remove dialog's buttons. Cancel closes it, Remove removes the
// source, and a click on either while the dialog is closed does nothing.
func TestSourcesRemoveClick(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	cmd, ok := s.Click(removeZone{Confirm: true})
	assert.True(t, ok)
	assert.Nil(t, cmd, "no dialog, no removal")

	s.cursor = 2
	_, _ = s.Key(keymap.Remove, "")

	cmd, ok = s.Click(removeZone{Confirm: false})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, s.removeOpen(), "Cancel closes the dialog")

	_, _ = s.Key(keymap.Remove, "")

	cmd, _ = s.Click(removeZone{Confirm: true})
	landed(t, s, cmd)
	assert.Equal(t, []string{designtest.ServerKey}, admin.Removed)
}

// TestSourcesScrollWindow covers the cards of a panel that fits two of the four:
//   - the wheel over a card scrolls one card and leaves the cursor on its card.
//   - the wheel scrolls a card over a card and over the blank part of the panel.
//   - the scrollbar shows the cards from the one nearest the row it is moved to, kept within the
//     cards there are.
//   - another list's scrollbar is left to the caller.
//   - a key that moves the cursor shows the cursor's page again.
func TestSourcesScrollWindow(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))
	count := len(boardList(server))

	s.Resize(layout.Rect{Col: 0, Row: 0, Width: 80, Height: style.BorderCells + 2*card.Stride})
	require.Equal(t, 2, s.visible)

	_, ok := s.Scroll(cardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.top(s.visible, count))
	assert.Zero(t, s.cursor)

	_, ok = s.Scroll(view.BackgroundZone{}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 2, s.top(s.visible, count), "the wheel scrolls the cards over the blank part of the panel too")
	assert.Zero(t, s.cursor)

	_, ok = s.ScrollTo(scrollbar.To{ID: cardsBar{}, First: 2, Visible: 2 * card.Stride})
	assert.True(t, ok)
	assert.Zero(t, s.top(s.visible, count), "row 2 is nearest the first card")

	_, ok = s.ScrollTo(scrollbar.To{ID: cardsBar{}, First: 100, Visible: 2 * card.Stride})
	assert.True(t, ok)
	assert.Equal(t, count-2, s.top(s.visible, count))

	_, ok = s.ScrollTo(scrollbar.To{ID: "another list", First: 0, Visible: 2 * card.Stride})
	assert.False(t, ok)
	assert.Equal(t, count-2, s.top(s.visible, count))

	_, _ = s.Key(keymap.Down, "")
	assert.Equal(t, 1, s.cursor)
	assert.Zero(t, s.top(s.visible, count), "the cursor's page shows again")
}

// TestSourcesDoubleClickAndScroll covers a double-click on a card focusing it and pressing the
// button enter presses, and the wheel over a card leaving the cursor on its card. Zones that are
// not cards are left to the caller.
func TestSourcesDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	server := &accounts.TestedServer{Err: nil, Tests: 0}
	s := testState(t, boardList(server))

	cmd, ok := s.DoubleClick(cardZone{Index: 1})
	assert.True(t, ok)
	landed(t, s, cmd)
	assert.Equal(t, 1, s.cursor)
	assert.Equal(t, 1, server.Tests, "a double-click tests the server")

	cmd, ok = s.Scroll(cardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.cursor)

	_, ok = s.DoubleClick(buttonZone{Label: caption.TestCopy, Index: 1})
	assert.False(t, ok)

	_, ok = s.Scroll(removeZone{Confirm: true}, keymap.Up)
	assert.False(t, ok)
}

// TestSourcesMenuPointer covers the pointer while the add source menu or the remove dialog shows:
//   - the Add source button opens the menu.
//   - a click in the menu's box keeps it open, and the wheel over it moves its cursor.
//   - the wheel and a double-click elsewhere do nothing, and a click elsewhere closes it.
//   - a click on an entry requests its kind's add flow.
//   - while the remove dialog shows, a click outside it, the wheel, and a double-click do nothing.
func TestSourcesMenuPointer(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	_, ok := s.Click(addZone{})
	require.True(t, ok)
	require.True(t, s.menuOpen())

	cmd, ok := s.Click(menu.BoxZone{})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, s.menuOpen(), "a click in the box keeps the menu")

	_, ok = s.Scroll(kindZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.adding.cursor)

	_, ok = s.Scroll(cardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.adding.cursor, "the wheel elsewhere leaves the menu alone")

	cmd, ok = s.DoubleClick(cardZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = s.Click(nil)
	assert.True(t, ok)
	assert.False(t, s.menuOpen(), "a click elsewhere closes the menu")

	s.OpenMenu()

	cmd, ok = s.Click(kindZone{Index: 2})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.AddSourceMsg{Kind: boardKinds()[2].Name}, cmd())
	assert.False(t, s.menuOpen())

	s.cursor = 1
	s.ask()
	require.True(t, s.removeOpen())
	assert.True(t, s.Menu())

	cmd, ok = s.Click(cardZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.cursor, "a click outside the dialog does nothing")

	_, ok = s.Scroll(cardZone{Index: 0}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, s.cursor)
	assert.True(t, s.removeOpen())
}

// TestSourcesResize covers a panel with no room closing the add source menu, and one with room
// keeping it.
func TestSourcesResize(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
	s.OpenMenu()

	assert.Nil(t, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}))
	assert.True(t, s.menuOpen())

	assert.Nil(t, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}))
	assert.False(t, s.menuOpen())
}

// TestSourcesBackground covers a right click on the panel's background giving the Sources view's
// own menu, with Add source.
func TestSourcesBackground(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	own, cmd, ok := s.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, view.ContextMenu{Title: Title, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.AddSourceLabel, Key: keymap.New},
	}, Places: nil}, own)
}

// TestSourcesCursorZone covers the zone the menu key opens a menu at, the card in focus.
func TestSourcesCursorZone(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))
	s.cursor = 2

	assert.Equal(t, cardZone{Index: 2}, s.CursorZone())
}

// TestSourcesHover covers the pointer over the open add source menu: the kind under it takes the
// cursor, and any other zone, or a closed menu, leaves the cursor where it is.
func TestSourcesHover(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accounts.TestedServer{Err: nil, Tests: 0}))

	s.Hover(kindZone{Index: 2})
	assert.Zero(t, s.adding.cursor, "no menu shows")

	s.OpenMenu()
	s.Hover(kindZone{Index: 2})
	assert.Equal(t, 2, s.adding.cursor)

	s.Hover(menu.BoxZone{})
	s.Hover(cardZone{Index: 0})
	assert.Equal(t, 2, s.adding.cursor)
}
