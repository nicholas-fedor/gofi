// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// ctrlKey builds the key press for ctrl and a letter.
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

// menuModel builds an 80x24 model over the local files and two servers, with the local files'
// first page loaded.
//
// Returns:
//   - *Model: the model.
//   - []*fakeBrowser: the browsers of the local files and the two servers, in display order.
func menuModel(t *testing.T) (*Model, []*fakeBrowser) {
	t.Helper()

	browsers := []*fakeBrowser{
		listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30), listingBrowser("server:2", 20, 20),
	}

	m, _ := browsingModel(t, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	return m, browsers
}

// TestMenuKeys covers the keys of the source menu:
//   - ctrl+s opens it on the active source.
//   - the movement keys move its cursor within the sources.
//   - esc and ctrl+s close it without a switch.
func TestMenuKeys(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)
	_, gen := m.lineup.generation()

	assert.Equal(t, "ctrl+s", ctrlKey('s').String())

	press(t, m, ctrlKey('s'))
	require.True(t, m.view.menu.open)
	assert.Equal(t, 0, m.view.menu.cursor, "the cursor starts on the active source")
	assert.Equal(t, []string{localName, "server 1", "server 2"}, entryNames(m.view.menu.entries))

	// steps lists each key with where the menu cursor should be after it.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
	}{
		{keyRune('j'), 1},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 2},
		{keyRune('j'), 2},
		{keyRune('k'), 1},
		{tea.KeyPressMsg{Code: tea.KeyUp}, 0},
		{keyRune('k'), 0},
	}

	for _, step := range steps {
		press(t, m, step.key)
		assert.Equal(t, step.cursor, m.view.menu.cursor, step.key.String())
	}

	press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.view.menu.open, "esc closes the menu")

	press(t, m, ctrlKey('s'))
	press(t, m, keyRune('j'))
	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.menu.open, "ctrl+s closes the menu")

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after, "closing switches nothing")
	assert.Equal(t, localName, m.view.albums.Source())
}

// TestMenuSelect covers enter making the source under the cursor active. The menu closes, and a new
// generation cancels the old requests. The new source lists from its first album. Enter on the
// active source only closes the menu.
func TestMenuSelect(t *testing.T) {
	t.Parallel()

	m, browsers := menuModel(t)
	_, gen := m.lineup.generation()

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 7}))

	press(t, m, ctrlKey('s'))
	press(t, m, keyRune('j'))
	press(t, m, keyRune('j'))
	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.False(t, m.view.menu.open)
	assert.Equal(t, "server 2", m.view.albums.Source())
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Empty(t, browsers[1].queries, "the source between is not asked")
	assert.Equal(t, []int{0}, browsers[2].offsets())

	length, more := m.view.albums.Length()
	assert.Equal(t, 20, length)
	assert.False(t, more)

	_, next := m.lineup.generation()
	assert.Equal(t, gen+1, next)

	press(t, m, ctrlKey('s'))
	assert.Equal(t, 2, m.view.menu.cursor, "the cursor opens on the new source")

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd)
	assert.False(t, m.view.menu.open)

	_, same := m.lineup.generation()
	assert.Equal(t, next, same, "choosing the active source keeps the generation")
}

// TestMenuTakesKeys covers the open menu taking every key press. List, tab, source and playback
// keys do nothing, and ctrl+r does not refresh. The quit keys still quit. The controller mock has
// no expectations, so a key that reached it would fail the test.
func TestMenuTakesKeys(t *testing.T) {
	t.Parallel()

	m, browsers := menuModel(t)
	_, gen := m.lineup.generation()

	press(t, m, ctrlKey('s'))

	for _, key := range []tea.KeyPressMsg{
		keyRune(']'), keyRune('['), keyRune('3'), keyRune('G'), keyRune('a'), keyRune('n'),
		{Code: tea.KeySpace},
		ctrlKey('r'),
	} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	assert.True(t, m.view.menu.open)
	assert.Equal(t, tabAlbums, m.view.tab)
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Len(t, browsers[0].queries, 1, "nothing was asked again")

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after)

	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, ctrlKey('c')))
}

// TestMenuOpensOnBrowseTabs covers ctrl+s opening the menu on the Albums, Artists and Tracks tabs,
// whose panels have a source picker. ctrl+s does nothing on another tab or in the mini player. A
// resize out of the compact layout closes the open menu, which only that layout draws.
func TestMenuOpensOnBrowseTabs(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)

	press(t, m, tabPress(tabQueue))
	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.menu.open, "the Queue tab has no source picker")

	// The compact layout has no sidebar, so only the open menu names the second server.
	for _, key := range []rune{'1', '3'} {
		press(t, m, keyRune(key))
		press(t, m, ctrlKey('s'))
		assert.True(t, m.view.menuOpen(), "tab %c", key)
		assert.Contains(t, plainFrame(m), "server 2", "tab %c draws the menu", key)

		press(t, m, keyCode(tea.KeyEscape))
		require.False(t, m.view.menuOpen())
	}

	press(t, m, keyRune('2'))
	press(t, m, ctrlKey('s'))
	require.True(t, m.view.menu.open)

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.menu.open, "the mini player draws no menu")

	press(t, m, ctrlKey('s'))
	assert.False(t, m.view.menu.open)
}

// TestMenuLiveUpdates covers the open menu showing statuses and counts as they change: a server
// that fails its first page reads offline, and once its listing tells its total, the count
// shows. The local files show their count from the start.
func TestMenuLiveUpdates(t *testing.T) {
	t.Parallel()

	// The refused credentials warn of the server, and the warning's timer runs on the bubble's
	// clock as the commands drain.
	synctest.Test(t, func(t *testing.T) {
		m, browsers := menuModel(t)
		browsers[1].err = fmt.Errorf("albums: %w", source.ErrSignIn)

		press(t, m, ctrlKey('s'))
		press(t, m, keyRune('j'))
		pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
		press(t, m, ctrlKey('s'))

		want := []tuiview.Choice{
			{Key: "local", Name: localName, Count: 40, Status: source.StatusConnected, Counted: true},
			{Key: "server:1", Name: "server 1", Count: 0, Status: source.StatusSignIn, Counted: false},
			{Key: "server:2", Name: "server 2", Count: 0, Status: source.StatusUnchecked, Counted: false},
		}

		assert.Equal(t, want, m.view.menu.entries)
		assert.Contains(t, plainFrame(m), "▲ server 1  sign in")

		browsers[1].err = fmt.Errorf("albums: %w", errRefused)
		drain(t, m, m.refreshSource())

		want[1].Status = source.StatusOffline
		assert.Equal(t, want, m.view.menu.entries, "a later outcome shows while the menu is open")
		assert.Contains(t, plainFrame(m), "× server 1  offline")

		browsers[1].err = nil
		drain(t, m, m.refreshSource())

		want[1].Status, want[1].Count, want[1].Counted = source.StatusConnected, 30, true
		assert.Equal(t, want, m.view.menu.entries)
		assert.Contains(t, plainFrame(m), "● server 1     30", "a count takes the cells of 1,046")
	})
}

// TestMenuEntries covers the entries listing every source in display order, with its status, its
// count once known, and a server's host.
func TestMenuEntries(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	list[1].Status = source.StatusOffline
	list[2].Host = "music.home.lan"

	set := newLineup(t.Context(), list)
	set.tallied("s0", kindAlbums, 1046)
	set.tallied("s2", kindAlbums, 0)

	assert.Equal(t, []tuiview.Choice{
		{Key: "s0", Name: "source 0", Host: "", Count: 1046, Status: source.StatusUnchecked, Counted: true},
		{Key: "s1", Name: "source 1", Host: "", Count: 0, Status: source.StatusOffline, Counted: false},
		{Key: "s2", Name: "source 2", Host: "music.home.lan", Count: 0, Status: source.StatusUnchecked, Counted: true},
	}, menuEntries(set, kindAlbums))

	assert.Empty(t, menuEntries(newLineup(t.Context(), nil), kindAlbums))
}

// entryNames returns the names of menu entries, in order.
func entryNames(entries []tuiview.Choice) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}

	return names
}

// plainFrame draws the model's current frame as plain text.
func plainFrame(m *Model) string {
	return render(m.width, m.height, &m.state, &m.view, &m.palette).Plain()
}
