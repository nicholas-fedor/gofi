// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestClick covers clicks on the view's zones.
//
// A row moves the focus to the results and selects its result. A group's header scopes the search
// to its source and back to every source. The scope moves on to the next, and any other zone is
// left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0)

	cmd, ok := s.Click(results.RowZone{Row: album})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, album, selected(s))
	assert.False(t, s.Typing(), "the click moves the focus to the results")

	cmd, ok = s.Click(results.GroupZone{Key: library.SearchNavidromeKey})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, library.SearchNavidromeKey, s.list.Scope())

	_, ok = s.Click(results.GroupZone{Key: library.SearchNavidromeKey})
	require.True(t, ok)
	assert.Empty(t, s.list.Scope(), "a header while one source is searched searches every source")

	_, ok = s.Click(scopeZone{})
	require.True(t, ok)
	assert.Equal(t, "local", s.list.Scope())

	_, ok = s.Click("elsewhere")
	assert.False(t, ok)
}

// TestContext covers a right click on a result selecting it and giving its name with the view's own
// entries. A track and an album take the entries that play and queue them, and an artist takes Open.
// A zone that is no row gives no menu.
func TestContext(t *testing.T) {
	t.Parallel()

	found := library.NavidromeSearchResults()
	plays := []string{caption.PlayLabel, caption.PlayNextLabel, caption.AddToQueueLabel}

	// tests maps the label of each kind of result to the title and the entries of the menu of its
	// first row.
	tests := map[string]struct {
		// title is the menu's title.
		title string
		// entries are the labels of its entries.
		entries []string
	}{
		"TRACKS":  {title: found.Tracks[0].Title, entries: plays},
		"ALBUMS":  {title: found.Albums[0].Title, entries: plays},
		"ARTISTS": {title: found.Artists[0].Name, entries: []string{caption.OpenLabel}},
	}

	for label, want := range tests {
		t.Run(label, func(t *testing.T) {
			t.Parallel()

			s := navidromeState(t, nil)
			openAt(s, 30)

			row := rowOf(t, s, library.SearchNavidromeKey, label, 0)

			own, cmd, ok := s.Context(results.RowZone{Row: row})
			require.True(t, ok)
			assert.Nil(t, cmd)
			assert.Equal(t, row, selected(s))
			assert.False(t, s.Typing(), "the right click moves the focus to the results")
			assert.Equal(t, want.title, own.Title)

			entries := make([]string, 0, len(own.Entries))
			for i := range own.Entries {
				entries = append(entries, own.Entries[i].Label)
			}

			assert.Equal(t, want.entries, entries)
		})
	}

	t.Run("no row", func(t *testing.T) {
		t.Parallel()

		s := navidromeState(t, nil)
		openAt(s, 30)

		_, _, ok := s.Context(scopeZone{})
		assert.False(t, ok)
	})
}

// TestContextKeepsResult covers the menu of the last track shown of a search of every source, after
// the answer of another source left the track no line. Each entry still acts on that track.
func TestContextKeepsResult(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	s := newStateWith(t, library.IdleSearchMembers(t), &view.Runtime{Player: ctrl, Call: callNow(t), Load: loadNow(t)})
	openAt(s, 30)
	require.NotNil(t, s.setQuery("boards"))
	require.NotEmpty(t, s.tick(tickMsg{gen: s.gen}))

	local := answerMsg{key: source.LocalKey, gen: s.gen}
	local.answer.Results = library.SearchResults()
	s.answer(&local)

	s.list.Move(keymap.End)

	row := selected(s)
	last, ok := s.list.FocusedTrack()
	require.True(t, ok)

	own, _, ok := s.Context(results.RowZone{Row: row})
	require.True(t, ok)

	late := answerMsg{key: library.SearchNavidromeKey, gen: s.gen}
	late.answer.Results = library.NavidromeSearchResults()
	s.answer(&late)
	require.NotEqual(t, row, selected(s), "the track has no line left")

	items := []queue.Item{queue.ItemOf(last)}
	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()
	ctrl.EXPECT().PlayNext(mock.Anything, items).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()

	for i := range own.Entries {
		cmd, ok := s.Update(own.Entries[i].Ask)
		require.True(t, ok)
		assert.Nil(t, run(t, cmd))
	}
}

// TestDoubleClickAndScroll covers a double-click on a row, which selects and opens its result, and
// the wheel over a row, which moves the focus to the results and scrolls them with the cursor left
// on its result. Other zones are left to the caller.
func TestDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0)

	cmd, ok := s.DoubleClick(results.RowZone{Row: album})
	require.True(t, ok)
	assert.Nil(t, cmd, "an album of a source no longer listed plays nothing")

	_, ok = s.DoubleClick(results.GroupZone{Key: library.SearchNavidromeKey})
	assert.False(t, ok, "a header opens nothing")

	s.FocusInput()

	_, ok = s.Scroll(results.RowZone{Row: album}, keymap.Down)
	require.True(t, ok)
	assert.False(t, s.Typing())
	assert.Equal(t, "album", selectedKind(s))

	_, ok = s.Scroll(scopeZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestCursorZone covers the zone the menu key opens a menu at, which is the row of the result under
// the cursor.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	track := rowOf(t, s, library.SearchNavidromeKey, "TRACKS", 0)

	_, _, ok := s.Context(results.RowZone{Row: track})
	require.True(t, ok)
	assert.Equal(t, results.RowZone{Row: track}, s.CursorZone())
}
