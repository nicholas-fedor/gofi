// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/source/roster"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestSourceSetStep covers next and previous moving the active source by one place and
// wrapping around at either end. A set of one source or none has nowhere to move, so it keeps
// its generation, and every move to another source starts a new one.
func TestSourceSetStep(t *testing.T) {
	t.Parallel()

	next := func(s *sourceSet) bool { return s.next() }
	previous := func(s *sourceSet) bool { return s.previous() }

	// tests lists the set, the move and where the active source should end up.
	tests := []struct {
		// move is the switch to make.
		move func(s *sourceSet) bool
		// name names the case.
		name string
		// size is how many sources the set holds.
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

			list := lineup(t, tt.size)
			set := newSourceSet(t.Context(), list)
			set.index = tt.start

			before, gen := set.generation()

			assert.Equal(t, tt.changed, tt.move(set))
			assert.Equal(t, tt.want, set.index)

			after, nextGen := set.generation()
			if tt.changed {
				assert.Equal(t, gen+1, nextGen, "a switch starts a new generation")
				require.ErrorIs(t, before.Err(), context.Canceled, "a switch cancels the old generation")
			} else {
				assert.Equal(t, gen, nextGen, "staying keeps the generation")
				assert.Same(t, before, after)
			}

			require.NoError(t, after.Err())

			active, ok := set.active()
			if tt.size == 0 {
				assert.False(t, ok, "no source is active in an empty set")

				return
			}

			require.True(t, ok)
			assert.Equal(t, list[tt.want].Key, active.Key)
		})
	}
}

// TestSourceSetGeneration covers every way to start a generation canceling the context of the
// one before it, and handing out a live context and the next generation number. Each
// generation derives from the set's parent, so canceling the parent ends the current one.
func TestSourceSetGeneration(t *testing.T) {
	t.Parallel()

	// tests lists each way to start a new generation.
	tests := []struct {
		// bump starts the new generation.
		bump func(s *sourceSet)
		// name names the case.
		name string
	}{
		{name: "next", bump: func(s *sourceSet) { s.next() }},
		{name: "previous", bump: func(s *sourceSet) { s.previous() }},
		{name: "refresh", bump: func(s *sourceSet) { s.refresh() }},
		{name: "bump", bump: func(s *sourceSet) { s.bump() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parent, cancel := context.WithCancel(t.Context())
			defer cancel()

			set := newSourceSet(parent, lineup(t, 2))

			first, gen := set.generation()
			require.NoError(t, first.Err())
			assert.Equal(t, uint64(1), gen, "the first generation is 1")

			tt.bump(set)

			second, nextGen := set.generation()
			require.ErrorIs(t, first.Err(), context.Canceled)
			require.NoError(t, second.Err())
			assert.Equal(t, gen+1, nextGen)

			cancel()
			require.ErrorIs(t, second.Err(), context.Canceled, "the generation derives from the parent")
		})
	}
}

// TestSourceSetRefresh covers ctrl+r reaching a server's cache. Albums asked for twice reach
// the server once, and after a refresh the same page reaches it again. Refreshing a source
// whose browser keeps nothing, such as the local files, only starts a new generation.
func TestSourceSetRefresh(t *testing.T) {
	t.Parallel()

	t.Run("server", func(t *testing.T) {
		t.Parallel()

		query := media.AlbumQuery{Artist: "", Offset: 0, Limit: 100}
		page := media.Page[media.Album]{
			Items: []media.Album{{Source: "subsonic:3", Ref: "al-1", Title: "Mezzanine", Artist: "Massive Attack"}},
			Total: 1,
		}

		server := sourcemocks.NewMockServer(t)
		server.EXPECT().Albums(mock.Anything, query).Return(page, nil).Times(2)
		server.EXPECT().Source().Return(nil).Once()

		acct := accounts.Account{ID: 3, Name: "attic", Kind: "subsonic", InSearch: true}
		set := newSourceSet(t.Context(), []source.Connection{
			roster.Local(nil, true), designtest.Served(t, &acct, server, nil),
		})
		require.True(t, set.next(), "the server follows the local files")

		// browse asks the active source for the first page, in the current generation.
		browse := func() {
			ctx, _ := set.generation()
			src, ok := set.active()
			require.True(t, ok)

			got, err := src.Browser.Albums(ctx, query)
			require.NoError(t, err)
			assert.Equal(t, page, got)
		}

		browse()
		browse()
		server.AssertNumberOfCalls(t, "Albums", 1)

		set.refresh()
		browse()
		server.AssertNumberOfCalls(t, "Albums", 2)
	})

	t.Run("uncached", func(t *testing.T) {
		t.Parallel()

		set := newSourceSet(t.Context(), lineup(t, 1))

		set.refresh()

		_, gen := set.generation()
		assert.Equal(t, uint64(2), gen)
	})
}

// TestSourceSetReport covers the outcome of a call setting the status of its source, and the
// outcomes that say nothing about the source being dropped: those of an old generation, of a
// canceled call, and of a source the set does not hold.
func TestSourceSetReport(t *testing.T) {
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
			name: "refused credentials", key: "s1", err: fmt.Errorf("albums: %w: %w", source.ErrSignIn, subsonic.ErrBadCredentials),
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

			set := newSourceSet(t.Context(), lineup(t, 2))

			_, gen := set.generation()
			if tt.stale {
				set.bump()
			}

			set.report(gen, tt.key, tt.err)

			got := make([]source.Status, 0, len(tt.want))
			for _, src := range set.all() {
				got = append(got, src.Status)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestSourceSetParticipants covers every source taking part in search in display order, with
// its searcher, key, name and in-search setting, a server that could not be connected
// included.
func TestSourceSetParticipants(t *testing.T) {
	t.Parallel()

	list := lineup(t, 2)
	list[1].InSearch = false

	down := source.Unreachable{Err: errors.New("connect den: unknown source kind")}
	list = append(list, source.Connection{
		Browser: down, Searcher: down, Err: down.Err, Key: "tape:7", Name: "den", Kind: "tape",
		Status: source.StatusOffline, InSearch: true,
	})

	set := newSourceSet(t.Context(), list)

	want := []search.Participant{
		{Searcher: list[0].Searcher, Key: "s0", Name: "source 0", InSearch: true},
		{Searcher: list[1].Searcher, Key: "s1", Name: "source 1", InSearch: false},
		{Searcher: down, Key: "tape:7", Name: "den", InSearch: true},
	}

	got := set.participants()
	assert.Equal(t, want, got)

	got[0].Name = "changed"
	assert.Equal(t, want, set.participants(), "the participants are a new slice")

	assert.Empty(t, newSourceSet(t.Context(), nil).participants())
}

// TestSourceSetCopies covers the set keeping its own copy of the sources it is given and
// handing out copies, so neither its caller nor a reader can change what it lists.
func TestSourceSetCopies(t *testing.T) {
	t.Parallel()

	list := lineup(t, 2)
	set := newSourceSet(t.Context(), list)

	list[0].Name = "changed"

	all := set.all()
	all[1].Name = "changed"

	assert.Equal(t, []string{"source 0", "source 1"}, []string{set.all()[0].Name, set.all()[1].Name})
}

// TestSourceSetChoose covers choosing a source by its key: another source becomes active in a new
// generation, while the active source, a source that keeps playlists alone or a key the set does
// not hold changes nothing and keeps the generation.
func TestSourceSetChoose(t *testing.T) {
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

			set := newSourceSet(t.Context(), lineup(t, 4))
			set.index, set.list[3].PlaylistsOnly = 1, true

			before, gen := set.generation()

			assert.Equal(t, tt.changed, set.choose(tt.key))
			assert.Equal(t, tt.want, set.position())

			_, next := set.generation()
			if tt.changed {
				assert.Equal(t, gen+1, next)
				require.ErrorIs(t, before.Err(), context.Canceled)

				return
			}

			assert.Equal(t, gen, next)
			require.NoError(t, before.Err())
		})
	}

	assert.False(t, newSourceSet(t.Context(), nil).choose("s0"), "an empty set has nothing to choose")
}

// TestSourceSetTotals covers the set remembering each source's album count once told, the last
// count told winning, and a source never told having none.
func TestSourceSetTotals(t *testing.T) {
	t.Parallel()

	set := newSourceSet(t.Context(), lineup(t, 2))

	_, ok := set.total("s0")
	assert.False(t, ok)

	set.tallied("s0", kindAlbums, 500)
	set.tallied("s0", kindAlbums, 1046)
	set.tallied("s1", kindAlbums, 0)

	n, ok := set.total("s0")
	assert.True(t, ok)
	assert.Equal(t, 1046, n)

	n, ok = set.total("s1")
	assert.True(t, ok, "an empty listing counts")
	assert.Zero(t, n)
}

// TestSourceSetByKey covers finding a source by its key, activating it in a new generation even
// when it is active already, and a key the set does not hold changing nothing.
func TestSourceSetByKey(t *testing.T) {
	t.Parallel()

	set := newSourceSet(t.Context(), lineup(t, 3))
	_, gen := set.generation()
	src, ok := set.byKey("s2")
	assert.Equal(t, "source 2", src.Name)
	assert.True(t, ok)
	assert.False(t, set.activate("gone"))
	assert.True(t, set.activate("s0"), "the active source starts a new generation")
	assert.True(t, set.activate("s2"))
	assert.Equal(t, 2, set.position())

	_, after := set.generation()
	assert.Equal(t, gen+2, after)
}

// position returns where the active source sits in display order.
//
// Returns:
//   - int: the position, or 0 when the set holds no source.
func (s *sourceSet) position() int {
	return s.index
}
