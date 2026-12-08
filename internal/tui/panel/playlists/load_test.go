// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestOpen covers the view opening on the first source it lists and asking for its first page.
// The page sets the source's status under the lineup's generation and its count of playlists.
// Opening again with the pages loaded requests nothing. Opening once the source it listed is gone
// lists the first source again.
func TestOpen(t *testing.T) {
	t.Parallel()

	lister, server := youtubeLister(), &playlists.PlaylistLister{Listing: playlists.ServerPlaylistRows()}
	r := newRig(t, nil, youtubeSource(lister), serverSource(server))

	assert.Empty(t, r.open(t))

	assert.Equal(t, accounts.YouTubeKey, r.s.SourceKey())
	assert.Equal(t, "YouTube", r.s.source)
	assert.Equal(t, []catalog.PlaylistQuery{{Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.PlaylistSourceOrder}}, lister.Pages)
	assert.Equal(t, []report{{err: nil, key: accounts.YouTubeKey, gen: lineupGen}}, r.lineup.reports)
	assert.Equal(t, map[string]int{accounts.YouTubeKey: 14}, r.lineup.tallies)

	length, more := r.s.playlists.Length()
	assert.Equal(t, 14, length)
	assert.False(t, more)

	assert.Nil(t, r.s.Open(), "the listing has loaded")

	r.listed = r.listed[1:]
	r.open(t)
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey(), "the source listed is gone")
	assert.Len(t, server.Pages, 1)
}

// TestChoose covers choosing the source the view lists apart from the active source: another
// source lists from its first playlist, while the source listed already and a key no source has
// change nothing.
func TestChoose(t *testing.T) {
	t.Parallel()

	lister, server := youtubeLister(), &playlists.PlaylistLister{Listing: playlists.ServerPlaylistRows()}
	r := newRig(t, nil, youtubeSource(lister), serverSource(server))
	r.open(t)

	assert.Nil(t, r.s.Choose(accounts.YouTubeKey), "the view lists it already")
	assert.Nil(t, r.s.Choose(source.LocalKey), "the local files list no playlists")

	r.s.playlists.Point(4)
	settle(t, r.s, r.s.Choose(designtest.ServerKey))

	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())
	assert.Equal(t, 0, r.s.playlists.Cursor(), "from the first playlist")
	assert.Len(t, server.Pages, 1)
	assert.Equal(t, playlists.ServerPlaylists, r.lineup.tallies[designtest.ServerKey])
}

// TestStep covers [ and ] stepping through the sources in the source menu's order, wrapping
// around at either end. They do nothing while the view lists one source.
func TestStep(t *testing.T) {
	t.Parallel()

	r := newRig(t, ownLibrary(), ownSource(ownLister()),
		serverSource(&playlists.PlaylistLister{Listing: playlists.ServerPlaylistRows()}), youtubeSource(youtubeLister()))
	r.open(t)
	require.Equal(t, source.PlaylistsKey, r.s.SourceKey(), "gofi's own playlists come first")

	settle(t, r.s, sources{state: r.s}.Step(1))
	assert.Equal(t, designtest.ServerKey, r.s.SourceKey())

	settle(t, r.s, sources{state: r.s}.Step(-1))
	settle(t, r.s, sources{state: r.s}.Step(-1))
	assert.Equal(t, accounts.YouTubeKey, r.s.SourceKey(), "[ wraps around to the last source")

	settle(t, r.s, sources{state: r.s}.Step(1))
	assert.Equal(t, source.PlaylistsKey, r.s.SourceKey(), "] wraps around to the first source")

	r.listed = r.listed[:1]
	assert.Nil(t, sources{state: r.s}.Step(1), "one source steps nowhere")
}

// TestStalePages covers pages that no longer belong to the listing. A page requested in an older
// generation of the view, or of another source, is dropped, and the source's status and count are
// unchanged.
func TestStalePages(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	_, gen := r.s.generation()
	rows := playlists.ServerPlaylistRows()
	page := catalog.Page[catalog.Album]{Items: []catalog.Album{albumOf(&rows[0])}, Total: 99}
	reports := len(r.lineup.reports)

	for _, msg := range []pageMsg{
		{Err: nil, Key: accounts.YouTubeKey, Page: page, Index: 0, Gen: gen - 1},
		{Err: nil, Key: designtest.ServerKey, Page: page, Index: 0, Gen: gen},
	} {
		cmd, ok := r.s.Update(msg)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	length, _ := r.s.playlists.Length()
	assert.Equal(t, 14, length, "the stale pages are dropped")
	assert.Len(t, r.lineup.reports, reports)
	assert.Equal(t, 14, r.lineup.tallies[accounts.YouTubeKey])
}

// TestFailedPage covers a page that does not load, whose failure sets the source's status and
// fails the listing, with no count of playlists.
func TestFailedPage(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	lister.Err = errRefused
	r := newRig(t, nil, youtubeSource(lister))

	r.open(t)

	require.Len(t, r.lineup.reports, 1)
	require.ErrorIs(t, r.lineup.reports[0].err, errRefused)
	assert.Equal(t, uint64(lineupGen), r.lineup.reports[0].gen)
	require.ErrorIs(t, r.s.playlists.Err(), errRefused)
	assert.Empty(t, r.lineup.tallies)
}

// TestRefresh covers ctrl+r. The source drops what it keeps and lists again from its first
// playlist. The detail remains open and loads its tracks again. The pages and tracks requested
// before the refresh are dropped.
func TestRefresh(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))

	assert.Nil(t, r.s.refresh(), "nothing to refresh before the view opens")

	r.open(t)
	r.openAt(t, 1)

	_, oldGen := r.s.generation()
	rows := playlists.YouTubePlaylistRows()
	oldPage := func() tea.Msg {
		return pageMsg{
			Err: nil, Key: accounts.YouTubeKey, Index: 0, Gen: oldGen,
			Page: catalog.Page[catalog.Album]{Items: []catalog.Album{albumOf(&rows[0])}, Total: 1},
		}
	}
	oldTracks := r.s.askDetail((*detail.Detail).Reload)
	reports := len(r.lineup.reports)

	settle(t, r.s, r.s.refresh())

	assert.Equal(t, []string{accounts.YouTubeKey}, r.lineup.refreshed)
	assert.Len(t, lister.Pages, 2, "a refresh lists the playlists again")
	assert.Equal(t, 0, r.s.playlists.Cursor(), "from the first playlist")
	assert.True(t, r.s.detailed(), "the open stays open")
	assert.True(t, r.s.loaded())
	assert.Equal(t, []string{"PLboard01", "PLboard01"}, lister.Asked, "the open loads again")
	assert.Len(t, r.lineup.reports, reports+2)

	settle(t, r.s, oldPage)
	settle(t, r.s, oldTracks)

	assert.Len(t, r.lineup.reports, reports+2, "the answers asked for before the refresh are dropped")

	for _, each := range r.lineup.reports {
		require.NotErrorIs(t, each.err, context.Canceled)
	}

	assert.True(t, r.s.loaded(), "the stale tracks leave the open's rows alone")
}

// TestSourcesReadLive covers the sources read at each call. Once the view's source is no longer
// among them, loading, fetching, choosing and opening ask it nothing. A source that lists no
// playlists is asked nothing either.
func TestSourcesReadLive(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)
	r.s.playlists.Window.Reset()

	r.listed = nil

	assert.Nil(t, r.s.load())
	assert.Nil(t, r.s.Choose(accounts.YouTubeKey))
	assert.Nil(t, r.s.Open())
	assert.Nil(t, r.s.refresh())
	assert.Len(t, lister.Pages, 1, "the removed source is asked nothing")

	r.listed = []listedSource{{Lists: nil, Key: "bare:1", Name: "Bare"}}
	assert.Nil(t, r.s.Choose("bare:1"), "a source with no playlists is asked nothing")
	assert.Equal(t, "bare:1", r.s.SourceKey())
}

// TestResize covers fitting the view to a smaller panel: the list scrolls to keep its cursor in
// sight, and the open detail fits the panel.
func TestResize(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.s.playlists.Point(13)

	assert.Nil(t, r.s.Resize(layout.Rect{Col: 0, Row: 0, Width: 80, Height: 5 + style.BorderCells + table.HeaderRows}))
	assert.Equal(t, 9, r.s.playlists.Visible(5).Offset)

	r.openAt(t, 0)
	r.s.Resize(layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight})
	assert.Contains(t, drawnDetail(t, r), "1–15 of 412", "the detail fits the panel")
}

// TestChanged covers gofi's own playlists changing while the view lists them. A new playlist
// shows. A renamed one renames the open detail, which keeps its cursor. A deleted one closes the
// detail without a status. The change lists nothing again while the view lists another source.
func TestChanged(t *testing.T) {
	t.Parallel()

	r, lister, lib := ownRig(t)
	r.openAt(t, playlists.OwnCursor)
	pointDetail(t, r, 1)

	title := focusedTitle(r)

	lister.Listing[playlists.OwnCursor].Title = "Late Late Night"
	lister.Listing = append(lister.Listing, lister.Listing[3])
	lister.Listing[len(lister.Listing)-1].Title = "Kitchen Disco"

	settle(t, r.s, r.s.changed())

	opened, ok := r.s.opened()
	require.True(t, ok, "the open stays open")
	assert.Equal(t, "Late Late Night", opened.Title)
	assert.Equal(t, title, focusedTitle(r), "the open keeps its cursor")
	assert.True(t, r.s.loaded())

	length, _ := r.s.playlists.Length()
	assert.Equal(t, playlists.OwnRows+1, length, "the new playlist shows")

	delete(lib.Rows, playlists.LateNightID)
	reports := len(r.lineup.reports)

	settle(t, r.s, r.s.changed())

	assert.False(t, r.s.detailed(), "the deleted playlist's open closes")
	assert.Len(t, r.lineup.reports, reports+1, "the listing reports, the deleted playlist does not")

	r.s.key = accounts.YouTubeKey
	assert.Nil(t, r.s.changed(), "another source lists nothing again")
}

// TestCreatingRow covers the row that creates a playlist after the last of gofi's own, which the
// list counts and scrolls to once the listing has loaded.
func TestCreatingRow(t *testing.T) {
	t.Parallel()

	r, _, _ := ownRig(t)

	length, more := r.s.playlists.Length()
	assert.Equal(t, playlists.OwnRows, length)
	assert.False(t, more)
	assert.False(t, r.s.creating())

	r.s.playlists.Point(99)
	assert.Equal(t, playlists.OwnRows, r.s.playlists.Cursor(), "the cursor stops on the row that creates one")
	assert.True(t, r.s.creating())
}

// TestUpdate covers the messages the view handles whether it shows or not. The pages of playlists
// ask for the pages still missing. The tracks of the detail land too. The view handles no other
// message.
func TestUpdate(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.s.show(&r.listed[0])
	_, gen := r.s.generation()

	rows := playlists.YouTubePlaylistRows()
	full := slices.Repeat([]catalog.Album{albumOf(&rows[0])}, catalog.DefaultPageSize)
	page := catalog.Page[catalog.Album]{Items: full, Total: 2 * catalog.DefaultPageSize}

	_ = r.s.load()

	_, ok := r.s.Update(pageMsg{
		Err: nil, Key: accounts.YouTubeKey, Page: page, Index: 0, Gen: gen,
	})
	assert.True(t, ok)

	r.s.playlists.Point(90)
	assert.NotNil(t, r.s.load(), "the listing asks for the pages still missing")

	cmd, ok := r.s.Update(detail.TracksMsg{Key: accounts.YouTubeKey, Ref: playlists.LikedRef, Gen: gen})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = r.s.Update(detail.EditedMsg{Err: nil})
	assert.True(t, ok, "the view lands its edits")
}

// TestUpdateChanged covers the view following a change to the playlists, the favorites or the
// plays while it lists gofi's own lists, and leaving a change to the stations.
func TestUpdateChanged(t *testing.T) {
	t.Parallel()

	r, _, _ := ownRig(t)

	for _, kind := range []changes.Kind{changes.KindPlaylists, changes.KindFavorites, changes.KindHistory} {
		cmd, ok := r.s.Update(ask.ChangedMsg{Kind: kind})
		assert.True(t, ok, "%v", kind)
		assert.NotNil(t, cmd, "%v lists them again", kind)
	}

	_, ok := r.s.Update(ask.ChangedMsg{Kind: changes.KindStations})
	assert.False(t, ok)
}

// TestUpdateTabKey covers a tab's key closing the playlist detail, which makes the Playlists key
// go back to the listing.
func TestUpdateTabKey(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	require.True(t, r.s.detailed())

	cmd, ok := r.s.Update(view.TabKeyMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.s.detailed())
}
