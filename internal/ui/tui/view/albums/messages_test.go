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
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestPageReports covers the outcome of every page of albums that lands setting the status of its
// source, and the total of a listing of every album that tells it becoming the source's count. A
// page from an old generation and a page of another source say nothing.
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
		{name: "success with a total", key: sources.LocalKey, total: 30, lands: true, counted: true},
		{name: "success without a total", key: sources.LocalKey, total: media.TotalUnknown, lands: true},
		{name: "failure", key: sources.LocalKey, err: refused, lands: true},
		{name: "canceled", key: sources.LocalKey, err: canceled, lands: true},
		{name: "old generation", key: sources.LocalKey, total: 30, stale: true},
		{name: "another source", key: "server:1", total: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup := newState(t, &designtest.AlbumsBrowser{}, nil)
			s.albums.Missing(0, compactRows)

			gen := lineup.gen
			if tt.stale {
				gen--
			}

			page := listingPage(designtest.AlbumListing(sources.LocalKey, 150), 0, tt.total)
			cmd, ok := s.Update(pageMsg{err: tt.err, key: tt.key, page: page, index: 0, gen: gen})

			require.True(t, ok)
			assert.Nil(t, cmd)
			assert.Equal(t, tt.lands, len(lineup.reports) == 1)

			count, counted := lineup.tallies[sources.LocalKey]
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

			listing := designtest.AlbumListing(sources.LocalKey, 30)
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

// TestPageFailure covers a page that fails: the listing stops asking for more, the cursor gives up
// on its held album, and no source means no page lands.
func TestPageFailure(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Err: errRefused}
	s, _ := newState(t, files, nil)
	s.held = "7"

	settle(t, s, s.Load())

	assert.Empty(t, s.held)
	require.ErrorIs(t, s.albums.Err(), errRefused)
	assert.Nil(t, s.Load(), "a failed listing asks for nothing more")

	s.deps.Active = func() *Source { return nil }
	s.Show()
	s.albums.Missing(0, compactRows)

	_, ok := s.Update(pageMsg{err: nil, key: sources.LocalKey, page: listingPage(nil, 0, 0), index: 0, gen: 1})
	require.True(t, ok)

	length, more := s.Length()
	assert.Zero(t, length, "no page lands without a source")
	assert.True(t, more)
}

// TestPageKeepsAlbum covers the cursor going back to its held album once the album's row lands,
// and giving up on an album that is not near enough once every page around the cursor landed.
func TestPageKeepsAlbum(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(sources.LocalKey, 30), Total: 30}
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

// TestUpdateOthers covers the messages the view leaves to its caller, such as its request to open
// an album's detail.
func TestUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	for _, msg := range []tea.Msg{OpenMsg{Album: designtest.BoardAlbums()[0]}, tea.KeyPressMsg{Code: tea.KeyEnter}} {
		cmd, ok := s.Update(msg)

		assert.False(t, ok)
		assert.Nil(t, cmd)
	}
}
