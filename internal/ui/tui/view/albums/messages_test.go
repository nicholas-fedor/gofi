// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestPageReports covers the outcome of every page of albums that lands setting the status of its
// source. The total of a listing of every album that tells it becomes the source's count. A page
// from an old generation and a page of another source say nothing.
func TestPageReports(t *testing.T) {
	t.Parallel()

	refused := fmt.Errorf("load albums: %w", errRefused)
	canceled := fmt.Errorf("load albums: %w", context.Canceled)

	// tests lists each page with whether it lands and the count the source ends with.
	tests := []struct {
		err     error
		name    string
		key     string
		total   int
		stale   bool
		lands   bool
		counted bool
	}{
		{name: "success with a total", key: source.LocalKey, total: 30, lands: true, counted: true},
		{name: "success without a total", key: source.LocalKey, total: media.TotalUnknown, lands: true},
		{name: "failure", key: source.LocalKey, err: refused, lands: true},
		{name: "canceled", key: source.LocalKey, err: canceled, lands: true},
		{name: "old generation", key: source.LocalKey, total: 30, stale: true},
		{name: "another source", key: "server:1", total: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup := newState(t, &designtest.AlbumsBrowser{}, nil)
			_ = s.Load()

			gen := lineup.gen
			if tt.stale {
				gen--
			}

			page := listingPage(designtest.AlbumListing(source.LocalKey, 150), 0, tt.total)
			cmd, ok := s.Update(pageMsg{
				Err: tt.err, Key: tt.key, Page: page, Index: 0, Gen: gen,
			})

			require.True(t, ok)
			assert.Nil(t, cmd)
			assert.Equal(t, tt.lands, len(lineup.reports) == 1)

			count, counted := lineup.tallies[source.LocalKey]
			assert.Equal(t, tt.counted, counted)

			if tt.counted {
				assert.Equal(t, 30, count)
			}
		})
	}
}

// TestPageCounts covers the totals that do not count the source: one artist's albums, a random
// sample and the favorites alone.
func TestPageCounts(t *testing.T) {
	t.Parallel()

	// tests lists each listing that says nothing of the source's count.
	tests := []struct {
		name  string
		ready func(s *State)
	}{
		{name: "an artist's albums", ready: func(s *State) { s.Filter(Artist{Ref: "ar-1", Name: "Air"}) }},
		{name: "a random sample", ready: func(s *State) {
			s.order.offer(serverSorts())
			s.order.all = media.SortRandom
		}},
		{name: "the favorites", ready: func(s *State) { s.order.favorites = true }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listing := designtest.AlbumListing(source.LocalKey, 30)
			files := &designtest.AlbumsBrowser{Listing: listing, ByArtist: map[string][]media.Album{"ar-1": listing}, Total: 30}
			s, lineup := newState(t, files, files)
			tt.ready(s)

			settle(t, s, s.Load())

			length, _ := s.Length()
			assert.Equal(t, 30, length, "the page lands")
			assert.Empty(t, lineup.tallies)
		})
	}
}

// TestPageFailure covers a page that fails. The listing stops asking for more and the cursor
// gives up on its held album. With no source, no page lands.
func TestPageFailure(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Err: errRefused}
	s, _ := newState(t, files, nil)
	s.held = "7"

	settle(t, s, s.Load())

	assert.Empty(t, s.held)
	require.ErrorIs(t, s.albums.Err(), errRefused)
	assert.Nil(t, s.Load(), "a failed listing asks for nothing more")

	lineupOf(s).list = nil
	s.Show()

	_, ok := s.Update(pageMsg{
		Err: nil, Key: source.LocalKey, Page: listingPage(nil, 0, 0), Index: 0, Gen: 1,
	})
	require.True(t, ok)

	length, more := s.Length()
	assert.Zero(t, length, "no page lands without a source")
	assert.True(t, more)
}

// TestPageKeepsAlbum covers the cursor going back to its held album once the album's row lands,
// and giving up on an album that is not near enough once every page around the cursor landed.
func TestPageKeepsAlbum(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(source.LocalKey, 30), Total: 30}
	s, _ := newState(t, files, nil)
	s.held = "7"

	settle(t, s, s.Load())
	assert.Equal(t, 7, s.Cursor())
	assert.Empty(t, s.held)

	s.Show()
	s.held = "gone"

	settle(t, s, s.Load())
	assert.Equal(t, 0, s.Cursor())
	assert.Empty(t, s.held, "an album that is not near enough is given up on")
}

// TestUpdateOthers covers the messages the view leaves to its caller, such as a key press.
func TestUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	for _, msg := range []tea.Msg{view.ToastMsg{}, tea.KeyPressMsg{Code: tea.KeyEnter}} {
		cmd, ok := s.Update(msg)

		assert.False(t, ok)
		assert.Nil(t, cmd)
	}
}

// TestUpdateOpenAlbum covers the TUI's hand-off of an album to open: the view drops an artist's
// filter, shows its listing, and opens the album's detail, loading its tracks and the first albums.
func TestUpdateOpenAlbum(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	s.Filter(Artist{Ref: "Massive Attack", Name: "Massive Attack"})

	album := designtest.DetailAlbum()

	cmd, ok := s.Update(view.OpenAlbumMsg{Album: album})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Empty(t, s.Artist().Ref, "every album of the source shows under it")

	opened, ok := s.detail.Album()
	require.True(t, ok)
	assert.Equal(t, album, opened)
}

// TestUpdateListing covers the view following a new listing of the active source, whether it shows
// or not: another source drops the artist filter and the album detail, a refresh keeps them, a
// scan keeps the cursor's album to go back to, and a dropped filter lists every album. Each loads
// the first pages.
func TestUpdateListing(t *testing.T) {
	t.Parallel()

	artist := Artist{Ref: "ar-1", Name: "Massive Attack"}
	album := designtest.DetailAlbum()

	// tests lists each reason with the filter and detail it leaves.
	tests := []struct {
		name     string
		why      view.Relist
		filtered bool
		detailed bool
	}{
		{"another source", view.Switched, false, false},
		{"a refresh", view.Refreshed, true, true},
		{"a dropped filter", view.Unfiltered, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
			s.Filter(artist)
			s.detail.Open(&album)

			cmd, ok := s.Update(view.ListingMsg{Why: tt.why})
			require.True(t, ok)
			assert.NotNil(t, cmd, "the first pages load")
			assert.Equal(t, tt.filtered, s.Artist().Ref != "")

			_, open := s.detail.Album()
			assert.Equal(t, tt.detailed, open)
		})
	}

	s, _ := boardState(t)
	focused, ok := s.albums.Focused()
	require.True(t, ok)

	_, ok = s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.Equal(t, focused.Ref, s.held, "a scan goes back to the cursor's album once it lands")
}

// TestUpdateHandOffs covers what the TUI hands the Albums view alone or every view: a tab's key
// closes the album detail, and an artist to open lists the artist's albums with the detail closed.
func TestUpdateHandOffs(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	album := designtest.DetailAlbum()

	s.detail.Open(&album)

	cmd, ok := s.Update(view.TabKeyMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.detail.Album()
	assert.False(t, open, "a tab's key closes the detail")

	s.detail.Open(&album)

	cmd, ok = s.Update(view.OpenArtistMsg{Artist: media.Artist{Source: source.LocalKey, Ref: "ar-1", Name: "Air"}})
	require.True(t, ok)
	assert.NotNil(t, cmd, "the artist's first albums load")
	assert.Equal(t, Artist{Ref: "ar-1", Name: "Air"}, s.Artist())

	_, open = s.detail.Album()
	assert.False(t, open)
}
