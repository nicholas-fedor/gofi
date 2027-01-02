// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestLineupDrop covers removing a source. The others stay in order, and the removed one forgets
// its count. A key the follower does not hold changes nothing.
func TestLineupDrop(t *testing.T) {
	t.Parallel()

	// tests lists each removal with the sources left after it.
	tests := []struct {
		// name names the case.
		name string
		// dropped is the key of the removed source.
		dropped string
		// want is the keys of the sources left, in order.
		want []string
		// held is whether the follower had the source.
		held bool
	}{
		{name: "the first", dropped: "s0", want: []string{"s1", "s2", "s3"}, held: true},
		{name: "the last", dropped: "s3", want: []string{"s0", "s1", "s2"}, held: true},
		{name: "between", dropped: "s2", want: []string{"s0", "s1", "s3"}, held: true},
		{name: "unknown", dropped: "s9", want: []string{"s0", "s1", "s2", "s3"}, held: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := NewFollower(mockSources(t, 4))
			set.Tallied(tt.dropped, CountAlbums, 7)

			assert.Equal(t, tt.held, set.Drop(tt.dropped))
			assert.Equal(t, tt.want, keysOf(set.All()))

			_, counted := set.Total(tt.dropped)
			assert.Equal(t, !tt.held, counted, "a removed source forgets its count")
		})
	}
}

// TestLineupAdd covers a server the user added joining the sources after the local files and among
// the other servers by name. A key the follower already holds changes nothing.
func TestLineupAdd(t *testing.T) {
	t.Parallel()

	server := func(key, name string) source.Connection {
		return source.Connection{Key: key, Name: name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true}
	}

	set := NewFollower([]source.Connection{
		{Key: source.LocalKey, Name: localName, Kind: source.LocalKey}, server("b:1", "beta"), server("d:2", "Delta"),
	})

	set.Add(new(server("a:3", "Alpha")))
	set.Add(new(server("c:4", "charlie")))
	set.Add(new(server("z:5", "Zulu")))
	set.Add(new(server("c:4", "again")))

	assert.Equal(t, []string{source.LocalKey, "a:3", "b:1", "c:4", "d:2", "z:5"}, keysOf(set.All()))

	held, ok := set.ByKey("c:4")
	require.True(t, ok)
	assert.Equal(t, "charlie", held.Name, "a key already held changes nothing")

	alone := NewFollower(nil)
	alone.Add(new(server("a:1", "Alpha")))
	assert.Equal(t, []string{"a:1"}, keysOf(alone.All()))
}

// TestLineupReplace covers a server signed in to again taking its old place and starting its count
// over. A key the follower does not hold changes nothing.
func TestLineupReplace(t *testing.T) {
	t.Parallel()

	set := NewFollower(mockSources(t, 3))
	set.Tallied("s1", CountAlbums, 7)

	assert.True(t, set.Replace(&source.Connection{Key: "s1", Name: "again", Status: source.StatusUnchecked}))

	src, ok := set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, "again", src.Name)

	_, counted := set.Total("s1")
	assert.False(t, counted)

	assert.False(t, set.Replace(&source.Connection{Key: "s9", Name: "nowhere"}))
	assert.Len(t, set.All(), 3)
}

// TestLineupMarkInSearch covers putting a source in search or leaving it out, and a key the
// follower does not have, which changes nothing.
func TestLineupMarkInSearch(t *testing.T) {
	t.Parallel()

	set := NewFollower(mockSources(t, 2))

	set.MarkInSearch("s1", false)
	set.MarkInSearch("s9", false)

	inSearch := make([]bool, 0, 2)
	for _, src := range set.All() {
		inSearch = append(inSearch, src.InSearch)
	}

	assert.Equal(t, []bool{true, false}, inSearch)
}

// TestLineupReplaceRenamed covers a server renamed in an edit moving among the other servers by its
// new name, after the local files.
func TestLineupReplaceRenamed(t *testing.T) {
	t.Parallel()

	set := NewFollower([]source.Connection{
		{Key: source.LocalKey, Name: localName},
		{Key: "a:1", Name: "Alpha"},
		{Key: "m:2", Name: "Mid"},
		{Key: "z:3", Name: "Zulu"},
	})

	assert.True(t, set.Replace(&source.Connection{Key: "a:1", Name: "Yankee"}))
	assert.Equal(t, []string{source.LocalKey, "m:2", "a:1", "z:3"}, keysOf(set.All()))

	assert.True(t, set.Replace(&source.Connection{Key: "m:2", Name: "Aardvark"}))
	assert.Equal(t, []string{source.LocalKey, "m:2", "a:1", "z:3"}, keysOf(set.All()))
}

// TestLineupReportService covers a source that tells the status of its service. The source has that status
// after each call, whatever the call returned:
//   - a listing from memory leaves a source that needs a new sign-in as it is.
//   - a failure that another call's answer followed leaves the source connected.
//   - a source that is still unchecked keeps the status it was listed with.
//
// A canceled call changes nothing.
func TestLineupReportService(t *testing.T) {
	t.Parallel()

	// tests lists the outcomes of a call.
	tests := []struct {
		// err is what the call returned.
		err error
		// name names the case.
		name string
		// service is the status of the service.
		service source.Status
		// want is the status the source has then.
		want source.Status
	}{
		{name: "from memory", err: nil, service: source.StatusSignIn, want: source.StatusSignIn},
		{name: "answered since", err: errUnreachable, service: source.StatusConnected, want: source.StatusConnected},
		{name: "unchecked", err: nil, service: source.StatusUnchecked, want: source.StatusOffline},
		{name: "canceled", err: context.Canceled, service: source.StatusConnected, want: source.StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			list := mockSources(t, 1)
			list[0].Status, list[0].ServiceStatus = source.StatusOffline, func() source.Status { return tt.service }

			set := NewFollower(list)
			set.Report("s0", tt.err)

			assert.Equal(t, tt.want, set.All()[0].Status)
		})
	}
}

// listingOf returns a registry listing of sources with the numbers of their builds.
//
// Parameters:
//   - builds: the number of each source's build, by key.
//   - sources: the sources, in display order.
//
// Returns:
//   - source.Listing: the listing.
func listingOf(builds uint64, sources ...source.Connection) source.Listing {
	counted := make(map[string]uint64, len(sources))
	for i := range sources {
		counted[sources[i].Key] = builds
	}

	return source.Listing{Builds: counted, Sources: sources}
}

// TestLineupTake covers the follower following the source registry:
//   - a source added elsewhere shows.
//   - a source keeps the status its calls told and its counts while the registry has not built it
//     again, and loses both once it has.
//   - a count told before the source's first listing stays.
//   - a removed source forgets its counts.
func TestLineupTake(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	set := NewFollower(list)

	set.Report("s1", errUnreachable)
	set.Tallied("s1", CountAlbums, 12)

	set.Take(&source.Listing{Builds: map[string]uint64{"s0": 1, "s1": 1, "s2": 1}, Sources: list})

	held, ok := set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusOf(errUnreachable), held.Status, "a call's status stays over its first listing")

	added := mockSources(t, 4)[3]
	set.Add(&added)
	set.Tallied(added.Key, CountAlbums, 3)

	set.Take(new(listingOf(1, append(list, added)...)))
	assert.Len(t, set.All(), 4)

	count, known := set.Total(added.Key)
	assert.True(t, known, "a count told before the first listing stays")
	assert.Equal(t, 3, count)

	held, ok = set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusOf(errUnreachable), held.Status, "the same build keeps the status")

	rebuilt := listingOf(1, append(list, added)...)
	rebuilt.Builds["s1"] = 2

	set.Take(&rebuilt)

	held, ok = set.ByKey("s1")
	require.True(t, ok)
	assert.Equal(t, source.StatusUnchecked, held.Status, "a source built again starts over")

	_, known = set.Total("s1")
	assert.False(t, known, "and forgets its counts")

	set.Take(new(listingOf(1, list[0], list[2])))
	assert.Equal(t, []string{"s0", "s2"}, keysOf(set.All()))

	_, known = set.Total(added.Key)
	assert.False(t, known, "a removed source forgets its counts")

	empty := NewFollower(nil)
	empty.Take(&source.Listing{Builds: nil, Sources: nil})
	assert.Empty(t, empty.All())
}

// TestLineupTakeLocalSearch covers the music folders keeping their place in search as the TUI holds
// it, whatever the registry lists, since search.local decides it.
func TestLineupTakeLocalSearch(t *testing.T) {
	t.Parallel()

	local := source.Connection{Key: source.LocalKey, Name: "Local", InSearch: true}
	set := NewFollower([]source.Connection{local})
	set.MarkInSearch(source.LocalKey, false)

	set.Take(new(listingOf(1, local)))

	held, ok := set.ByKey(source.LocalKey)
	require.True(t, ok)
	assert.False(t, held.InSearch)
}

// TestNewSignIns covers the servers that need signing in to and did not before. One that needed
// it before is left out. With nothing listed before, the servers that need it are returned.
func TestNewSignIns(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	list[0].Status, list[2].Status = source.StatusSignIn, source.StatusSignIn
	set := NewFollower(list)

	before := []Choice{{Key: "s0", Status: source.StatusSignIn}, {Key: "s2", Status: source.StatusConnected}}

	assert.Equal(t, []string{"s2"}, keysOf(set.NewSignIns(before)))
	assert.Equal(t, []string{"s0", "s2"}, keysOf(set.NewSignIns(nil)))
	assert.Empty(t, NewFollower(mockSources(t, 2)).NewSignIns(nil))
}

// keysOf returns the keys of sources, in order.
//
// Parameters:
//   - sources: the sources.
//
// Returns:
//   - []string: their keys.
func keysOf(sources []source.Connection) []string {
	keys := make([]string, 0, len(sources))
	for i := range sources {
		keys = append(keys, sources[i].Key)
	}

	return keys
}

// TestApplyLocalSearch covers putting the music folders in search or leaving them out of the
// sources listed as search.local says, without a change to the servers.
func TestApplyLocalSearch(t *testing.T) {
	t.Parallel()

	listed := func() []source.Connection {
		return []source.Connection{
			{Key: source.LocalKey, InSearch: true},
			{Key: "subsonic:2", InSearch: true},
		}
	}

	off := listed()
	ApplyLocalSearch(off, false)
	assert.False(t, off[0].InSearch)
	assert.True(t, off[1].InSearch, "a server keeps its own place in search")

	on := listed()
	on[0].InSearch = false
	ApplyLocalSearch(on, true)
	assert.True(t, on[0].InSearch)
}

// TestLineupIndexOf covers each source's position in display order, and a key the follower does not
// have, which has no position.
func TestLineupIndexOf(t *testing.T) {
	t.Parallel()

	set := NewFollower(mockSources(t, 3))

	assert.Equal(t, 0, set.IndexOf("s0"))
	assert.Equal(t, 2, set.IndexOf("s2"))
	assert.Equal(t, -1, set.IndexOf("s9"))
}
