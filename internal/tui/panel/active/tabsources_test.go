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

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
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
