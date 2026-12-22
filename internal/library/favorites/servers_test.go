// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// starServer is the key of the server the tests sync favorites with.
const starServer = "subsonic:3"

// errStarsDown is the failure of a fake server that does not answer.
var errStarsDown = errors.New("server down")

// fakeStars is a server that keeps its user's favorites and records each change it takes. It
// refuses a whole call with a ref it does not know and fails every call while down.
type fakeStars struct {
	// starred are the favorites the server keeps.
	starred source.Starred
	// unknown are the refs the server does not know.
	unknown map[string]bool
	// calls records each change, such as star tracks s1.
	calls []string
	// mu guards the fields.
	mu sync.Mutex
	// down reports whether every call fails.
	down bool
	// downOnRefusal makes the server stop answering once it refuses a call.
	downOnRefusal bool
}

// The fake keeps favorites as a server does.
var _ source.Starrer = (*fakeStars)(nil)

// newFakeStars returns a server that keeps starred and knows every ref.
//
// Parameters:
//   - starred: the favorites the server starts with.
//
// Returns:
//   - *fakeStars: the server.
func newFakeStars(starred source.Starred) *fakeStars {
	return &fakeStars{
		starred: starred, unknown: map[string]bool{}, calls: nil, mu: sync.Mutex{}, down: false, downOnRefusal: false,
	}
}

// Star marks the refs, each kept with its ref as its title.
//
// Parameters:
//   - refs: the refs to mark.
//
// Returns:
//   - error: that the server is down, or does not know a ref.
func (f *fakeStars) Star(_ context.Context, refs source.StarRefs) error {
	return f.change("star", refs, func() {
		for _, ref := range refs.Tracks {
			f.starred.Tracks = append(f.starred.Tracks, source.Marked[catalog.Track]{
				At: time.Time{}, Item: catalog.Track{Source: starServer, Ref: ref, Title: ref},
			})
		}

		for _, ref := range refs.Albums {
			f.starred.Albums = append(f.starred.Albums, source.Marked[catalog.Album]{
				At: time.Time{}, Item: catalog.Album{Source: starServer, Ref: ref, Title: ref},
			})
		}

		for _, ref := range refs.Artists {
			f.starred.Artists = append(f.starred.Artists, source.Marked[catalog.Artist]{
				At: time.Time{}, Item: catalog.Artist{Source: starServer, Ref: ref, Name: ref},
			})
		}
	})
}

// Starred returns the favorites the server keeps.
//
// Returns:
//   - source.Starred: the favorites.
//   - error: that the server is down.
func (f *fakeStars) Starred(context.Context) (source.Starred, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.down {
		return source.Starred{}, errStarsDown
	}

	return source.Starred{
		Tracks: slices.Clone(f.starred.Tracks), Albums: slices.Clone(f.starred.Albums),
		Artists: slices.Clone(f.starred.Artists),
	}, nil
}

// Unstar unmarks the refs.
//
// Parameters:
//   - refs: the refs to unmark.
//
// Returns:
//   - error: that the server is down, or does not know a ref.
func (f *fakeStars) Unstar(_ context.Context, refs source.StarRefs) error {
	return f.change("unstar", refs, func() {
		f.starred.Tracks = slices.DeleteFunc(f.starred.Tracks, func(m source.Marked[catalog.Track]) bool {
			return slices.Contains(refs.Tracks, m.Item.Ref)
		})
		f.starred.Albums = slices.DeleteFunc(f.starred.Albums, func(m source.Marked[catalog.Album]) bool {
			return slices.Contains(refs.Albums, m.Item.Ref)
		})
		f.starred.Artists = slices.DeleteFunc(f.starred.Artists, func(m source.Marked[catalog.Artist]) bool {
			return slices.Contains(refs.Artists, m.Item.Ref)
		})
	})
}

// change records one change and makes it, or fails while the server is down or for a ref it does
// not know.
//
// Parameters:
//   - verb: the change's name, as it is recorded.
//   - refs: the refs it changes.
//   - apply: makes the change.
//
// Returns:
//   - error: that the server is down, or does not know a ref.
func (f *fakeStars) change(verb string, refs source.StarRefs, apply func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.down {
		return errStarsDown
	}

	for _, kind := range []struct {
		name string
		refs []string
	}{{"tracks", refs.Tracks}, {"albums", refs.Albums}, {"artists", refs.Artists}} {
		if len(kind.refs) > 0 {
			f.calls = append(f.calls, verb+" "+kind.name+" "+strings.Join(kind.refs, ","))
		}
	}

	if slices.ContainsFunc(slices.Concat(refs.Tracks, refs.Albums, refs.Artists), func(ref string) bool {
		return f.unknown[ref]
	}) {
		f.down = f.downOnRefusal

		return errStarsDown
	}

	apply()

	return nil
}

// sent returns the changes the server took, and forgets them.
//
// Returns:
//   - []string: the changes, in order.
func (f *fakeStars) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	calls := f.calls
	f.calls = nil

	return calls
}

// set changes what the fake keeps or whether it answers.
//
// Parameters:
//   - change: makes the change.
func (f *fakeStars) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()

	change()
}

// serverSong returns the queue item of a track of the test server.
//
// Parameters:
//   - ref: the track's ref.
//   - title: its title.
//
// Returns:
//   - queue.Item: the item.
func serverSong(ref, title string) queue.Item {
	return queue.ItemOf(catalog.Track{
		Source: starServer, Ref: ref, Title: title, Artist: "Massive Attack", ArtistRef: "ar1", Album: "Mezzanine",
		AlbumRef: "al1", Duration: 5 * time.Minute,
	})
}

// isFavorite reports whether the library keeps a track of the test server as a favorite.
//
// Parameters:
//   - t: the test.
//   - lib: the library.
//   - kind: what the ref refers to.
//   - ref: the track's ref.
//
// Returns:
//   - bool: whether it is a favorite.
func isFavorite(t *testing.T, lib *Library, kind Kind, ref string) bool {
	t.Helper()

	key := Key{Source: starServer, Ref: ref, Kind: kind}
	found, err := lib.Is(t.Context(), []Key{key})
	require.NoError(t, err)

	return found[key]
}

// TestServerOwnedChanges covers changing a favorite a server keeps:
//   - a toggle marks it on the server first, and unmarks it there.
//   - a removal unmarks it on the server.
//   - a server that fails, or one gofi is not connected to, changes nothing.
//   - without the running gofi the change is refused.
//   - a server gofi no longer lists leaves the favorite gofi's own.
//   - a local favorite changes nothing on a server.
func TestServerOwnedChanges(t *testing.T) {
	t.Parallel()

	lib := testLibrary(t, nil)
	server := newFakeStars(source.Starred{})
	require.NoError(t, lib.SyncServer(t.Context(), starServer, server))

	listed, connected := true, true
	lib.UseServers(func(key string) (source.Starrer, bool) {
		if key != starServer || !connected {
			return nil, listed
		}

		return server, listed
	})

	item := serverSong("s1", "Teardrop")
	fav, err := fromItem(&item, KindTrack)
	require.NoError(t, err)

	marked, err := lib.Toggle(t.Context(), []Favorite{fav})
	require.NoError(t, err)
	assert.True(t, marked)
	assert.Equal(t, []string{"star tracks s1"}, server.sent())

	_, err = lib.Toggle(t.Context(), []Favorite{fav})
	require.NoError(t, err)
	assert.Equal(t, []string{"unstar tracks s1"}, server.sent())
	assert.False(t, isFavorite(t, lib, KindTrack, "s1"))

	server.set(func() { server.down = true })

	_, err = lib.Toggle(t.Context(), []Favorite{fav})
	require.ErrorIs(t, err, errStarsDown)
	assert.False(t, isFavorite(t, lib, KindTrack, "s1"), "a failed mark changes nothing")

	server.set(func() { server.down = false })

	_, err = lib.add(t.Context(), &fav)
	require.NoError(t, err)
	assert.Equal(t, []string{"star tracks s1"}, server.sent())

	connected = false

	_, err = lib.Remove(t.Context(), fav.Key())
	require.ErrorIs(t, err, errServerDown)
	assert.True(t, isFavorite(t, lib, KindTrack, "s1"), "a server gofi is not connected to changes nothing")

	connected = true

	removed, err := lib.Remove(t.Context(), fav.Key())
	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, []string{"unstar tracks s1"}, server.sent())

	offline := testLibrary(t, nil)
	offline.db = lib.db

	_, err = offline.Toggle(t.Context(), []Favorite{fav})
	require.ErrorIs(t, err, errNeedsGofi, "a favorite a server owns needs the running gofi")

	listed = false

	_, err = lib.Toggle(t.Context(), []Favorite{fav})
	require.NoError(t, err)
	assert.Empty(t, server.sent(), "a server gofi no longer lists leaves the favorite gofi's own")
	assert.True(t, isFavorite(t, lib, KindTrack, "s1"))

	listed = true

	added(t, lib, song("Angel"), KindTrack)
	assert.Empty(t, server.sent(), "a local favorite never reaches a server")
}
