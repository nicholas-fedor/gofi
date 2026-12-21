// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errQueue is the failure of a queue that cannot be read.
var errQueue = errors.New("queue unreadable")

// queueOf returns a queue reader that reads queue, or fails with err when it is set.
//
// Parameters:
//   - queued: the queue.
//   - err: the read's failure, or nil.
//
// Returns:
//   - func(context.Context) (queue.Saved, error): the reader.
func queueOf(queued queue.Saved, err error) func(context.Context) (queue.Saved, error) {
	return func(context.Context) (queue.Saved, error) { return queued, err }
}

// TestMark covers what a target marks and unmarks:
//   - a station by its name, whatever is in the queue.
//   - the queue's current item or its album.
//   - nothing with no current item or with an empty queue.
//   - a queue that cannot be read.
func TestMark(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	_, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	fav, added, err := lib.Mark(ctx, Target{Station: "Groove Salad", Kind: KindStation})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, KindStation, fav.Kind)
	assert.Equal(t, "Groove Salad", fav.Title)

	_, _, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, queue.ErrNothingPlaying, "an empty queue has no current item")

	lib.saved = queueOf(queue.Saved{
		Items: []queue.Item{song("Angel"), song("Teardrop")}, Order: []int{0, 1}, Current: 1,
	}, nil)

	fav, added, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, "Teardrop", fav.Title)

	fav, added, err = lib.Mark(ctx, Target{Station: "", Kind: KindAlbum})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum}, fav.Key())

	fav, removed, err := lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, "Teardrop", fav.Title)

	_, removed, err = lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.False(t, removed)

	lib.saved = queueOf(queue.Saved{Current: -1}, nil)

	_, _, err = lib.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, queue.ErrNothingPlaying)

	lib.saved = queueOf(queue.Saved{}, errQueue)

	_, _, err = lib.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.ErrorIs(t, err, errQueue)

	_, _, err = lib.Mark(ctx, Target{Station: "nope", Kind: KindStation})
	require.ErrorIs(t, err, stations.ErrNoStation)
}

// TestResolve covers the favorite each kind of subject is. The subjects are a favorite itself, a
// queue item, a played track, a played station where gofi keeps no stations, a listed album, and a
// listed track.
func TestResolve(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	angel := song("Angel")
	held := FromAlbum(&catalog.Album{Source: source.LocalKey, Ref: "mezzanine", Title: "Mezzanine"})

	// subject returns a subject of a kind with no other field set yet.
	subject := func(kind Kind) Subject {
		return Subject{
			Favorite: nil, Play: nil, Item: nil, Station: nil, Artist: catalog.Artist{}, Album: catalog.Album{},
			Track: catalog.Track{}, Kind: kind,
		}
	}

	sub := subject(KindAlbum)
	sub.Favorite = &held

	fav, err := Resolve(ctx, lib, nil, &sub)
	require.NoError(t, err)
	assert.Equal(t, held, fav)

	sub = subject(KindTrack)
	sub.Item = &angel

	fav, err = Resolve(ctx, lib, nil, &sub)
	require.NoError(t, err)
	assert.Equal(t, TrackKey(source.LocalKey, angel.Ref), fav.Key())

	sub = subject(KindTrack)
	sub.Play = &angel

	fav, err = Resolve(ctx, lib, nil, &sub)
	require.NoError(t, err)
	assert.Equal(t, KindTrack, fav.Kind)

	sub.Kind = KindStation

	_, err = Resolve(ctx, lib, nil, &sub)
	require.ErrorIs(t, err, ErrNoStations)

	sub = subject(KindAlbum)
	sub.Album = catalog.Album{Source: source.LocalKey, Ref: "blue-lines", Title: "Blue Lines"}

	fav, err = Resolve(ctx, lib, nil, &sub)
	require.NoError(t, err)
	assert.Equal(t, "Blue Lines", fav.Title)

	sub = subject(AnyKind)
	sub.Track = catalog.Track{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A"}

	fav, err = Resolve(ctx, lib, nil, &sub)
	require.NoError(t, err)
	assert.Equal(t, KindTrack, fav.Kind)
}

// TestCurrentIs covers whether a queue item is a favorite. A track is one once it is marked, a
// radio stream counts as its station, and a stream of no station the user added is none.
func TestCurrentIs(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	angel := song("Angel")

	is, err := lib.CurrentIs(ctx, &angel)
	require.NoError(t, err)
	assert.False(t, is)

	added(t, lib, angel, KindTrack)

	is, err = lib.CurrentIs(ctx, &angel)
	require.NoError(t, err)
	assert.True(t, is)

	station, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad",
		stations.Details{})
	require.NoError(t, err)

	_, err = lib.add(ctx, new(FromStation(&station)))
	require.NoError(t, err)

	stream := queue.Item{Source: source.RadioKey, Ref: station.URL, Title: "Groove Salad"}

	is, err = lib.CurrentIs(ctx, &stream)
	require.NoError(t, err)
	assert.True(t, is, "a stream is its station")

	unknown := queue.Item{Source: source.RadioKey, Ref: "https://dead.example/air", Title: "Dead Air"}

	is, err = lib.CurrentIs(ctx, &unknown)
	require.NoError(t, err)
	assert.False(t, is, "a stream of no station is no favorite")
}
