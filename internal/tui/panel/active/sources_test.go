// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestLineupStep covers next and previous moving the active source by one place and wrapping around
// at either end. A set of one source or none has nowhere to move, so it keeps its generation, and
// every move to another source starts a new one.
func TestLineupStep(t *testing.T) {
	t.Parallel()

	next := func(s *Sources) bool { return s.Step(1) }
	previous := func(s *Sources) bool { return s.Step(-1) }

	// tests lists the sources, the move, and where the active source should end up.
	tests := []struct {
		// move is the switch to make.
		move func(s *Sources) bool
		// name names the case.
		name string
		// size is how many sources are listed.
		size int
		// start is the position of the active source before the move.
		start int
		// want is the position of the active source after the move.
		want int
		// changed is whether the move should change the active source.
		changed bool
	}{
		{name: "next moves forward", move: next, size: 3, start: 0, want: 1, changed: true},
		{name: "next wraps to the first", move: next, size: 3, start: 2, want: 0, changed: true},
		{name: "previous moves back", move: previous, size: 3, start: 2, want: 1, changed: true},
		{name: "previous wraps to the last", move: previous, size: 3, start: 0, want: 2, changed: true},
		{name: "next between two", move: next, size: 2, start: 1, want: 0, changed: true},
		{name: "next with one source stays", move: next, size: 1, start: 0, want: 0, changed: false},
		{name: "previous with one source stays", move: previous, size: 1, start: 0, want: 0, changed: false},
		{name: "next with no sources", move: next, size: 0, start: 0, want: 0, changed: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			list := MockSources(t, tt.size)
			set := NewSources(t.Context(), sourcelist.NewFollower(list))
			set.index = tt.start

			before, gen := set.Generation()

			assert.Equal(t, tt.changed, tt.move(set))
			assert.Equal(t, tt.want, set.index)

			after, nextGen := set.Generation()
			if tt.changed {
				assert.Equal(t, gen+1, nextGen, "a switch starts a new generation")
				require.ErrorIs(t, before.Err(), context.Canceled, "a switch cancels the old generation")
			} else {
				assert.Equal(t, gen, nextGen, "staying keeps the generation")
				assert.Same(t, before, after)
			}

			require.NoError(t, after.Err())

			active, ok := set.Active()
			if tt.size == 0 {
				assert.False(t, ok, "no source is active in an empty set")

				return
			}

			require.True(t, ok)
			assert.Equal(t, list[tt.want].Key, active.Key)
		})
	}
}

// TestLineupGeneration covers each way to start a generation canceling the context of the one
// before it, and handing out a live context and the next generation number. Each generation derives
// from the parent context of the sources, so canceling the parent ends the current one.
func TestLineupGeneration(t *testing.T) {
	t.Parallel()

	// tests lists each way to start a new generation.
	tests := []struct {
		// bump starts the new generation.
		bump func(s *Sources)
		// name names the case.
		name string
	}{
		{name: "next", bump: func(s *Sources) { s.Step(1) }},
		{name: "previous", bump: func(s *Sources) { s.Step(-1) }},
		{name: "refresh", bump: func(s *Sources) { s.Refresh() }},
		{name: "bump", bump: func(s *Sources) { s.Bump() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parent, cancel := context.WithCancel(t.Context())
			defer cancel()

			set := NewSources(parent, sourcelist.NewFollower(MockSources(t, 2)))

			first, gen := set.Generation()
			require.NoError(t, first.Err())
			assert.Equal(t, uint64(1), gen, "the first generation is 1")

			tt.bump(set)

			second, nextGen := set.Generation()
			require.ErrorIs(t, first.Err(), context.Canceled)
			require.NoError(t, second.Err())
			assert.Equal(t, gen+1, nextGen)

			cancel()
			require.ErrorIs(t, second.Err(), context.Canceled, "the generation derives from the parent")
		})
	}
}

// TestLineupRefresh covers ctrl+r reaching a server's cache.
//
// Albums asked for twice are fetched from the server once. After a refresh the same page is fetched
// from it again, and the server forgets its lookups. Refreshing a source whose browser keeps
// nothing, such as the local files, only starts a new generation.
func TestLineupRefresh(t *testing.T) {
	t.Parallel()

	t.Run("server", func(t *testing.T) {
		t.Parallel()

		query := catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 100}
		page := catalog.Page[catalog.Album]{
			Items: []catalog.Album{{Source: "subsonic:3", Ref: "al-1", Title: "Mezzanine", Artist: "Massive Attack"}},
			Total: 1,
		}

		server := sourcemocks.NewMockServer(t)
		server.EXPECT().Albums(mock.Anything, query).Return(page, nil).Times(2)
		server.EXPECT().Source().Return(nil).Once()
		server.EXPECT().Shelves().Return(source.Shelves{Genres: nil, Decades: nil}).Maybe()
		server.EXPECT().Orders().Return(source.Orders{}).Maybe()
		server.EXPECT().Stars().Return(nil).Maybe()
		server.EXPECT().Forget().Return().Once()

		acct := accounts.Account{ID: 3, Name: "attic", Kind: "subsonic", InSearch: true}
		set := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
			index.NewConnection(nil), accountstest.Served(t, &acct, server, nil),
		}))
		require.True(t, set.Step(1), "the server follows the local files")

		// browse asks the active source for the first page, in the current generation.
		browse := func() {
			ctx, _ := set.Generation()
			src, ok := set.Active()
			require.True(t, ok)

			got, err := src.Browser.Albums(ctx, query)
			require.NoError(t, err)
			assert.Equal(t, page, got)
		}

		browse()
		browse()
		server.AssertNumberOfCalls(t, "Albums", 1)

		set.Refresh()
		browse()
		server.AssertNumberOfCalls(t, "Albums", 2)
	})

	t.Run("uncached", func(t *testing.T) {
		t.Parallel()

		set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 1)))

		set.Refresh()

		_, gen := set.Generation()
		assert.Equal(t, uint64(2), gen)
	})
}

// TestLineupReport covers the outcome of a call setting the status of its source. It also covers
// the outcomes that say nothing about the source being dropped, which are those of an old
// generation, of a canceled call, and of an unlisted source.
func TestLineupReport(t *testing.T) {
	t.Parallel()

	// tests lists each outcome and the statuses the sources should end up with.
	tests := []struct {
		// err is the call's error.
		err error
		// name names the case.
		name string
		// key is the key of the source the call was made for.
		key string
		// want is the status of each source after the report.
		want []source.Status
		// stale is whether a new generation starts before the outcome comes back.
		stale bool
	}{
		{name: "success", key: "s1", err: nil, want: []source.Status{source.StatusUnchecked, source.StatusConnected}},
		{
			name: "refused credentials", key: "s1", err: fmt.Errorf("albums: %w: %w", source.ErrSignIn, accountstest.ErrRefused),
			want: []source.Status{source.StatusUnchecked, source.StatusSignIn},
		},
		{
			name: "unreachable", key: "s0", err: errors.New("dial tcp: connection refused"),
			want: []source.Status{source.StatusOffline, source.StatusUnchecked},
		},
		{
			name: "timed out", key: "s1", err: fmt.Errorf("albums: %w", context.DeadlineExceeded),
			want: []source.Status{source.StatusUnchecked, source.StatusOffline},
		},
		{
			name: "old generation", key: "s1", err: errors.New("dial tcp: connection refused"), stale: true,
			want: []source.Status{source.StatusUnchecked, source.StatusUnchecked},
		},
		{
			name: "canceled call", key: "s1", err: fmt.Errorf("albums: %w", context.Canceled),
			want: []source.Status{source.StatusUnchecked, source.StatusUnchecked},
		},
		{name: "unknown source", key: "s9", err: nil, want: []source.Status{source.StatusUnchecked, source.StatusUnchecked}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 2)))

			_, gen := set.Generation()
			if tt.stale {
				set.Bump()
			}

			set.Report(gen, tt.key, tt.err)

			got := make([]source.Status, 0, len(tt.want))
			for _, src := range set.follower.All() {
				got = append(got, src.Status)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestLineupCopies covers the sources copying the list they are given and handing out copies, so
// neither their caller nor a reader can change what they list.
func TestLineupCopies(t *testing.T) {
	t.Parallel()

	list := MockSources(t, 2)
	set := NewSources(t.Context(), sourcelist.NewFollower(list))

	list[0].Name = "changed"

	all := set.follower.All()
	all[1].Name = "changed"

	assert.Equal(t, []string{"source 0", "source 1"}, []string{set.follower.All()[0].Name, set.follower.All()[1].Name})
}

// TestLineupChoose covers choosing a source by its key. Another source becomes active in a new
// generation, while the active source, a source that keeps playlists alone, or an unlisted key
// changes nothing.
func TestLineupChoose(t *testing.T) {
	t.Parallel()

	// tests lists each choice and where the active source should end up.
	tests := []struct {
		// name names the case.
		name string
		// key is the key chosen.
		key string
		// want is the position of the active source after the choice.
		want int
		// changed is whether the choice should change the active source.
		changed bool
	}{
		{name: "another source", key: "s2", want: 2, changed: true},
		{name: "the active source", key: "s1", want: 1, changed: false},
		{name: "playlists alone", key: "s3", want: 1, changed: false},
		{name: "no such source", key: "s9", want: 1, changed: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			list := MockSources(t, 4)
			list[3].PlaylistsOnly = true

			set := NewSources(t.Context(), sourcelist.NewFollower(list))
			set.index = 1

			before, gen := set.Generation()

			assert.Equal(t, tt.changed, set.Choose(tt.key))
			assert.Equal(t, tt.want, set.position())

			_, next := set.Generation()
			if tt.changed {
				assert.Equal(t, gen+1, next)
				require.ErrorIs(t, before.Err(), context.Canceled)

				return
			}

			assert.Equal(t, gen, next)
			require.NoError(t, before.Err())
		})
	}

	assert.False(t, NewSources(t.Context(), sourcelist.NewFollower(nil)).Choose("s0"), "an empty set has nothing to choose")
}

// TestLineupTotals covers the sources remembering each source's album count once it is tallied, a
// later count in place of an earlier one. A source without a tally has no count.
func TestLineupTotals(t *testing.T) {
	t.Parallel()

	set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 2)))

	_, ok := set.follower.Total("s0")
	assert.False(t, ok)

	set.follower.Tallied("s0", sourcelist.CountAlbums, 500)
	set.follower.Tallied("s0", sourcelist.CountAlbums, 1046)
	set.follower.Tallied("s1", sourcelist.CountAlbums, 0)

	n, ok := set.follower.Total("s0")
	assert.True(t, ok)
	assert.Equal(t, 1046, n)

	n, ok = set.follower.Total("s1")
	assert.True(t, ok, "an empty listing counts")
	assert.Zero(t, n)
}

// TestLineupByKey covers finding a source by its key, telling whether it is listed, and activating
// it in a new generation, even when it is active already, and an unlisted key, which changes
// nothing.
func TestLineupByKey(t *testing.T) {
	t.Parallel()

	set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 3)))
	_, gen := set.Generation()
	src, ok := set.follower.ByKey("s2")
	assert.Equal(t, "source 2", src.Name)
	assert.True(t, ok)
	assert.False(t, set.Lists("gone"))
	assert.True(t, set.Lists("s2"))
	assert.False(t, set.Activate("gone"))
	assert.True(t, set.Activate("s0"), "the active source stays in its generation")
	assert.True(t, set.Activate("s2"))
	assert.Equal(t, 2, set.position())

	_, after := set.Generation()
	assert.Equal(t, gen+1, after, "another source starts a new generation")
}

// position returns the place of the active source in display order.
//
// Returns:
//   - int: the position, or 0 when no source is listed.
func (s *Sources) position() int {
	return s.index
}
