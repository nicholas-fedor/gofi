// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// TestLineupDropActive covers which source is active after a removal. The active source remains
// active when another one goes, and the first source becomes active, in a new generation, when the
// active one goes. An unlisted key changes nothing.
func TestLineupDropActive(t *testing.T) {
	t.Parallel()

	// tests lists each removal with the source active before and after it.
	tests := []struct {
		// name names the case.
		name string
		// active is the key of the source active before the removal.
		active string
		// dropped is the key of the removed source.
		dropped string
		// want is the key of the source active after it.
		want string
		// switched is whether the active source changes.
		switched bool
		// left is how many sources stay.
		left int
	}{
		{name: "before the active one", active: "s2", dropped: "s0", want: "s2", left: 3},
		{name: "after the active one", active: "s1", dropped: "s3", want: "s1", left: 3},
		{name: "the active one", active: "s2", dropped: "s2", want: "s0", switched: true, left: 3},
		{name: "unknown", active: "s1", dropped: "s9", want: "s1", left: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 4)))
			require.True(t, set.Activate(tt.active))

			_, before := set.Generation()

			assert.Equal(t, tt.switched, set.drop(tt.dropped))

			active, ok := set.Active()
			require.True(t, ok)
			assert.Equal(t, tt.want, active.Key)
			assert.Len(t, set.follower.All(), tt.left)

			_, after := set.Generation()
			assert.Equal(t, tt.switched, after != before, "only a switch starts a new generation")
		})
	}
}

// TestLineupAddActive covers the active source remaining active as servers the user added shift the
// list, and the first server added to an empty set of sources becoming active.
func TestLineupAddActive(t *testing.T) {
	t.Parallel()

	server := func(key, name string) source.Connection {
		return source.Connection{Key: key, Name: name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true}
	}

	set := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
		{Key: source.LocalKey, Name: localName, Kind: source.LocalKey}, server("b:1", "beta"), server("d:2", "Delta"),
	}))
	require.True(t, set.Activate("d:2"))

	set.add(new(server("a:3", "Alpha")))
	set.add(new(server("c:4", "charlie")))
	set.add(new(server("z:5", "Zulu")))
	set.add(new(server("c:4", "again")))

	active, ok := set.Active()
	require.True(t, ok)
	assert.Equal(t, "d:2", active.Key)
	assert.Equal(t, 4, set.position())

	alone := NewSources(t.Context(), sourcelist.NewFollower(nil))
	alone.add(new(server("a:1", "Alpha")))

	only, ok := alone.Active()
	require.True(t, ok)
	assert.Equal(t, "a:1", only.Key)
}

// TestLineupReplaceActive covers whether a server signed in to again or edited is the active
// source, the active source remaining active when a renamed server moves among the others, and an
// unlisted key, which changes nothing.
func TestLineupReplaceActive(t *testing.T) {
	t.Parallel()

	set := NewSources(t.Context(), sourcelist.NewFollower(MockSources(t, 3)))
	require.True(t, set.Activate("s1"))

	assert.True(t, set.replace(&source.Connection{Key: "s1", Name: "source 1", Status: source.StatusUnchecked}))
	assert.False(t, set.replace(&source.Connection{Key: "s2", Name: "other"}))
	assert.False(t, set.replace(&source.Connection{Key: "s9", Name: "nowhere"}))
	assert.Len(t, set.follower.All(), 3)

	renamed := NewSources(t.Context(), sourcelist.NewFollower([]source.Connection{
		{Key: source.LocalKey, Name: localName},
		{Key: "a:1", Name: "Alpha"},
		{Key: "m:2", Name: "Mid"},
		{Key: "z:3", Name: "Zulu"},
	}))
	require.True(t, renamed.Activate("m:2"))

	assert.False(t, renamed.replace(&source.Connection{Key: "a:1", Name: "Yankee"}))

	active, ok := renamed.Active()
	require.True(t, ok)
	assert.Equal(t, "m:2", active.Key, "the active source stays active")

	assert.True(t, renamed.replace(&source.Connection{Key: "m:2", Name: "Aardvark"}))

	active, _ = renamed.Active()
	assert.Equal(t, "m:2", active.Key)
	assert.Equal(t, 1, renamed.position())
}

// TestLineupTakeActive covers the active source remaining active while the registry lists it, and
// the first source becoming active in a new generation once it does not. An empty set of sources
// taking an empty listing has nothing to switch from.
func TestLineupTakeActive(t *testing.T) {
	t.Parallel()

	list := MockSources(t, 3)
	set := NewSources(t.Context(), sourcelist.NewFollower(list))
	require.True(t, set.Activate("s1"))

	_, gen := set.Generation()
	set.Report(gen, "s1", errUnreachable)

	builds := map[string]uint64{"s0": 1, "s1": 1, "s2": 1}
	assert.False(t, set.Take(&source.Listing{Builds: builds, Sources: list}), "the active source stays")

	active, ok := set.Active()
	require.True(t, ok)
	assert.Equal(t, "s1", active.Key)

	_, before := set.Generation()

	left := []source.Connection{list[0], list[2]}
	assert.True(t, set.Take(&source.Listing{Builds: map[string]uint64{"s0": 1, "s2": 1}, Sources: left}),
		"the active source left")

	active, ok = set.Active()
	require.True(t, ok)
	assert.Equal(t, "s0", active.Key)

	_, after := set.Generation()
	assert.Greater(t, after, before, "a new generation")

	empty := NewSources(t.Context(), sourcelist.NewFollower(nil))
	assert.False(t, empty.Take(&source.Listing{Builds: nil, Sources: nil}), "nothing to switch from")
}
