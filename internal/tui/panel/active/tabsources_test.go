// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// errTabLoad is the failure of a tab's call in the tests.
var errTabLoad = errors.New("server unreachable")

// TestTabReport covers a tab's reports. Each sets its source's status, and a failure of the
// current generation is logged under the tab's title. A canceled call, a source that offers no
// such listing, and a call of an older generation log nothing.
func TestTabReport(t *testing.T) {
	t.Parallel()

	// tests lists the outcome reported, whether it is from an older generation, and whether it is
	// logged.
	tests := []struct {
		err    error
		name   string
		stale  bool
		logged bool
	}{
		{name: "fine", err: nil},
		{name: "failed", err: errTabLoad, logged: true},
		{name: "canceled", err: fmt.Errorf("load: %w", context.Canceled)},
		{name: "no such listing", err: fmt.Errorf("load: %w", errors.ErrUnsupported)},
		{name: "older generation", err: errTabLoad, stale: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			log := zerolog.New(&logs)
			set := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{trackSource(source.LocalKey, localName, nil)}))
			tabs := &TabSources{sources: set, kind: sourcelist.CountTracks, log: &log, title: "Tracks"}
			_, gen := tabs.Generation()

			if tt.stale {
				set.Bump()
			}

			tabs.Report(gen, source.LocalKey, tt.err)

			assert.Equal(t, tt.logged, logs.Len() > 0)

			if tt.logged {
				assert.Contains(t, logs.String(), `"tab":"Tracks"`)
				assert.Equal(t, source.StatusOffline, set.follower.All()[0].Status)
			}
		})
	}
}

// TestTabSources covers the active source and the source menu's choices a tab reads. The
// choices leave out the sources that keep playlists alone, and count each source's albums once
// gofi knows them.
func TestTabSources(t *testing.T) {
	t.Parallel()

	lists := trackSource("lists:1", "lists", nil)
	lists.PlaylistsOnly = true

	set := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{trackSource(source.LocalKey, localName, nil), lists}))
	tabs := &TabSources{sources: set, kind: sourcelist.CountTracks, log: nil, title: "Tracks"}

	active, ok := tabs.Active()
	require.True(t, ok)
	assert.Equal(t, source.LocalKey, active.Key)

	set.follower.Tallied(source.LocalKey, sourcelist.CountAlbums, 12)

	choices := tabs.Choices()
	require.Len(t, choices, 1)
	assert.Equal(t, localName, choices[0].Name)
	assert.Equal(t, 12, choices[0].Count)
	assert.True(t, choices[0].Counted)

	_, ok = (&TabSources{sources: NewSources(t.Context(), sourcelist.NewFollower(nil)), kind: sourcelist.CountTracks}).Active()
	assert.False(t, ok, "no source")
}

// TestLineupParticipants covers every source taking part in search in display order, with
// its searcher, key, name and in-search setting, a server that could not be connected
// included.
func TestLineupParticipants(t *testing.T) {
	t.Parallel()

	list := MockSources(t, 2)
	list[1].InSearch = false

	down := source.Unreachable{Err: errors.New("connect den: unknown source kind")}
	list = append(list, source.Connection{
		Browser: down, Searcher: down, Err: down.Err, Key: "tape:7", Name: "den", Kind: "tape",
		Status: source.StatusOffline, InSearch: true,
	})

	set := NewSources(t.Context(), sourcelist.NewFollower(list)).ForTab(sourcelist.CountAlbums, nil, "")

	want := []search.Participant{
		{Searcher: list[0].Searcher, Key: "s0", Name: "source 0", InSearch: true},
		{Searcher: list[1].Searcher, Key: "s1", Name: "source 1", InSearch: false},
		{Searcher: down, Key: "tape:7", Name: "den", InSearch: true},
	}

	got := set.Participants()
	assert.Equal(t, want, got)

	got[0].Name = "changed"
	assert.Equal(t, want, set.Participants(), "the participants are a new slice")

	assert.Empty(t, NewSources(t.Context(), sourcelist.NewFollower(nil)).ForTab(sourcelist.CountAlbums, nil, "").Participants())
}

// TestTabPlaylists covers the tab's sources as the Playlists view reports to them: their
// generation, the status a call reports, the count of playlists they tally and the refresh of a
// source's cache.
func TestTabPlaylists(t *testing.T) {
	t.Parallel()

	server := &refreshingPlaylists{PlaylistLister: &playlists.PlaylistLister{}}
	set := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
		{Browser: &library.AlbumsBrowser{}, Lists: server, Refresh: server.Refresh, Key: "subsonic:1", Name: "Zeta"},
	}))
	tab := set.ForTab(sourcelist.CountPlaylists, nil, "")

	_, gen := tab.Generation()
	_, want := set.Generation()
	assert.Equal(t, want, gen)

	tab.Report(gen, "subsonic:1", context.DeadlineExceeded)
	assert.Equal(t, source.StatusOffline, set.follower.All()[0].Status)

	tab.Tallied("subsonic:1", 11)

	count, counted := set.follower.PlaylistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	tab.Refresh("subsonic:1")
	assert.Equal(t, 1, server.refreshed)
}

// TestAlbumsSourceSet covers the lineup as the Albums view lists under it: its generation, a
// new one, the status an outcome gives a source, and a source's album count.
//
// The local files list three albums.
func TestAlbumsSourceSet(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.AlbumListing(source.LocalKey, 3), Total: 3}
	follower := sourcelist.NewFollower([]source.Connection{library.WithCapabilities(&source.Connection{
		Browser: files, Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
		Status: source.StatusUnchecked, InSearch: true,
	})})
	sources := NewSources(t.Context(), follower)
	set := sources.ForTab(sourcelist.CountAlbums, nil, "")

	_, gen := set.Generation()
	set.Bump()

	_, after := set.Generation()
	assert.Equal(t, gen+1, after)

	set.Report(after, source.LocalKey, nil)
	set.Tallied(source.LocalKey, 3)

	src, ok := sources.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)

	count, counted := follower.Total(source.LocalKey)
	assert.True(t, counted)
	assert.Equal(t, 3, count)
}

// TestSearchSourceSet covers the lineup as the Search view sees it: its participants, its
// generation, and a report that sets a source's status.
//
// The sources are those of the search boards, in display order: Local, Jellyfin and Navidrome in
// search, and Plex out of it. Each lists 30 albums in every order a server offers, and finds
// nothing.
func TestSearchSourceSet(t *testing.T) {
	t.Parallel()

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, localName, true},
		{accountstest.JellyfinKey, "Jellyfin", true},
		{library.SearchNavidromeKey, "Navidrome", true},
		{library.SearchPlexKey, "Plex", false},
	}

	lineup := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		lineup = append(lineup, source.Connection{
			Browser:  &library.AlbumsBrowser{Listing: library.AlbumListing(entry.key, 30), Total: 30},
			Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}, Err: nil,
			Sorts: catalog.AlbumSorts(), Key: entry.key, Name: entry.name, Kind: "subsonic", Label: "Subsonic",
			Status: source.StatusUnchecked, InSearch: entry.inSearch,
		})
	}

	follower := sourcelist.NewFollower(lineup)
	sources := NewSources(t.Context(), follower)
	set := sources.ForTab(sourcelist.CountAlbums, nil, "")

	members := set.Participants()
	listed := follower.All()
	require.Len(t, members, len(listed))

	for i := range listed {
		want := search.Participant{
			Searcher: listed[i].Searcher, Key: listed[i].Key, Name: listed[i].Name, InSearch: listed[i].InSearch,
		}
		assert.Equal(t, want, members[i])
	}

	_, gen := set.Generation()
	_, want := sources.Generation()
	assert.Equal(t, want, gen)

	set.Report(gen, library.SearchNavidromeKey, library.ErrHTTP500)

	navidrome, ok := follower.ByKey(library.SearchNavidromeKey)
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, navidrome.Status)
}
