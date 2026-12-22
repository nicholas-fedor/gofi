// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// fakeLibrary keeps the favorites in memory, failing every change with err when set.
type fakeLibrary struct {
	// err fails the changes when set.
	err error
	// kept are the favorites, by key.
	kept map[favorites.Key]bool
}

// fakeStations finds every station by its ID and keeps every entry, failing with err when set.
type fakeStations struct {
	// err fails the lookups when set.
	err error
}

// The fakes take the place of the favorites and the stations.
var (
	_ Library  = (*fakeLibrary)(nil)
	_ Stations = fakeStations{}
)

// errFake is the failure the fakes return when a test sets them to fail.
var errFake = errors.New("fake failure")

// Current returns the favorite of a queue item, which for a stream is the station's.
//
// The marks look up only a track's favorite, so the kind is not read.
//
// Parameters:
//   - ctx: bounds the call.
//   - item: the queue item.
//
// Returns:
//   - favorites.Favorite: the favorite.
//   - error: the resolve failure.
func (*fakeLibrary) Current(ctx context.Context, item *queue.Item, _ favorites.Kind) (favorites.Favorite, error) {
	if item.Source == source.RadioKey {
		return favorites.FromStation(&stations.Station{ID: 9, Name: item.Title}), nil
	}

	return favorites.Resolve(ctx, nil, nil, &favorites.Subject{Play: item})
}

// Toggle marks every favorite, or unmarks them all when each is one already.
//
// Parameters:
//   - favs: the favorites.
//
// Returns:
//   - bool: whether they are marked now.
//   - error: the failure set.
func (l *fakeLibrary) Toggle(_ context.Context, favs []favorites.Favorite) (bool, error) {
	if l.err != nil {
		return false, l.err
	}

	mark := false

	for i := range favs {
		mark = mark || !l.kept[favs[i].Key()]
	}

	for i := range favs {
		l.kept[favs[i].Key()] = mark
	}

	return mark, nil
}

// Remove unmarks a favorite.
//
// Parameters:
//   - key: the favorite's key.
//
// Returns:
//   - bool: whether it was marked.
//   - error: the failure set, or nil.
func (l *fakeLibrary) Remove(_ context.Context, key favorites.Key) (bool, error) {
	was := l.kept[key]
	delete(l.kept, key)

	return was, l.err
}

// Find returns the station with an ID.
//
// Parameters:
//   - ref: the station's ID.
//
// Returns:
//   - stations.Station: the station.
//   - error: the failure set, or nil.
func (s fakeStations) Find(_ context.Context, ref string) (stations.Station, error) {
	return stations.Station{ID: 7, Name: "FIP " + ref}, s.err
}

// Keep returns the entry as a kept station.
//
// Parameters:
//   - entry: the entry.
//
// Returns:
//   - stations.Station: the station.
//   - error: the failure set, or nil.
func (s fakeStations) Keep(_ context.Context, entry *stations.Entry, _ stations.Details) (stations.Station, error) {
	return stations.Station{ID: 8, Name: entry.Name, URL: entry.URL}, s.err
}

// now runs work at once, under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - ask.Run: runs the work.
func now(t *testing.T) ask.Run {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// asks runs the commands of a batch and returns what they deliver.
//
// Parameters:
//   - cmd: the batch, or nil.
//
// Returns:
//   - []tea.Msg: the messages, in order.
func asks(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var all []tea.Msg

		for _, each := range batch {
			all = append(all, asks(each)...)
		}

		return all
	}

	return []tea.Msg{msg}
}

// TestFavoritesToggle covers the favorite key on a row.
//
// The change marks it and its mark follows when the outcome arrives, with a toast that names it and
// the views asked to list the favorites again, and a second press unmarks it. A queued radio stream
// marks its station's stream too.
func TestFavoritesToggle(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	row := favorites.Subject{Kind: favorites.KindAlbum}
	row.Album = catalog.Album{Source: source.LocalKey, Ref: "mezzanine", Title: "Mezzanine", Artist: "Massive Attack"}
	fav := favorites.FromAlbum(&row.Album)
	key := fav.Key()

	cmd, ok := f.Land(f.Toggle(&row, nil)())
	require.True(t, ok)
	assert.True(t, marks.is(key))
	assert.Equal(t, []tea.Msg{
		ask.ToastMsg{Err: nil, Title: favoredTitle, Body: "Mezzanine · Massive Attack", Kind: ask.Info},
		ask.ChangedMsg{Kind: changes.KindFavorites},
	}, asks(cmd))

	cmd, _ = f.Land(f.Toggle(&row, nil)())
	assert.False(t, marks.is(key))
	assert.Equal(t, unfavoredTitle, asks(cmd)[0].(ask.ToastMsg).Title) //nolint:forcetypeassert // The first ask is the toast.

	stream := favorites.Subject{Kind: favorites.KindTrack}
	stream.Item = &queue.Item{Source: source.RadioKey, Ref: "https://fip.example/hifi", Title: "FIP"}

	f.Land(f.Toggle(&stream, nil)())
	assert.True(t, marks.is(favorites.StreamKey("https://fip.example/hifi")))
}

// TestFavoritesToggleAll covers the favorite key on the tracks the user picked.
//
// One change marks them all and their marks follow when the outcome arrives, with one toast that
// counts them. A second press unmarks them all, a failure points at the log, and no rows change
// nothing.
func TestFavoritesToggleAll(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	subs := make([]favorites.Subject, 0, 2)
	keys := make([]favorites.Key, 0, 2)

	for _, title := range []string{"Teardrop", "Angel"} {
		sub := favorites.Subject{Kind: favorites.KindTrack}
		sub.Track = catalog.Track{Source: source.LocalKey, Ref: title, Title: title, Artist: "Massive Attack"}
		subs = append(subs, sub)
		keys = append(keys, favorites.TrackKey(source.LocalKey, title))
	}

	lib.kept[keys[0]] = true

	cmd, ok := f.Land(f.ToggleAll(subs)())
	require.True(t, ok)
	assert.True(t, marks.is(keys[0]))
	assert.True(t, marks.is(keys[1]))
	assert.Equal(t, []tea.Msg{
		ask.ToastMsg{Err: nil, Title: favoredTitle, Body: "2 tracks", Kind: ask.Info},
		ask.ChangedMsg{Kind: changes.KindFavorites},
	}, asks(cmd))

	cmd, _ = f.Land(f.ToggleAll(subs)())
	assert.False(t, marks.is(keys[1]))
	assert.Equal(t, unfavoredTitle, asks(cmd)[0].(ask.ToastMsg).Title) //nolint:forcetypeassert // The first ask is the toast.

	lib.err = errFake
	cmd, _ = f.Land(f.ToggleAll(subs)())
	assert.Equal(t, []tea.Msg{ask.ToastMsg{
		Err: errFake, Title: favoriteFailedTitle, Body: ask.FailureBody(nil), Kind: ask.Error,
	}}, asks(cmd))

	assert.Nil(t, f.ToggleAll(nil), "no rows")
	assert.Nil(t, NewFavorites(nil, nil, &marks, now(t)).ToggleAll(subs), "gofi keeps no favorites")
}

// TestFavoritesRemoveSeveral covers unmarking several favorites at once, as x does on the rows of
// Favorites the user picked. Their marks drop with one toast that counts them, and an empty set
// changes nothing.
func TestFavoritesRemoveSeveral(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	favs := []favorites.Favorite{
		{Kind: favorites.KindTrack, Source: source.LocalKey, Ref: "teardrop", Title: "Teardrop"},
		{Kind: favorites.KindTrack, Source: source.LocalKey, Ref: "angel", Title: "Angel"},
	}

	for i := range favs {
		lib.kept[favs[i].Key()] = true
		marks.set(favs[i].Key(), true)
	}

	cmd, ok := f.Land(f.Remove(favs)())
	require.True(t, ok)
	assert.False(t, marks.is(favs[0].Key()))
	assert.False(t, marks.is(favs[1].Key()))
	assert.Empty(t, lib.kept[favs[0].Key()])
	assert.Equal(t, []tea.Msg{
		ask.ToastMsg{Err: nil, Title: unfavoredTitle, Body: "2 tracks", Kind: ask.Info},
		ask.ChangedMsg{Kind: changes.KindFavorites},
	}, asks(cmd))

	assert.Nil(t, f.Remove(nil))
}

// TestFavoritesFound covers a station Browse found, which is kept and marked in one step, and one
// whose name another station has, which says so in a toast.
func TestFavoritesFound(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	sub := favorites.Subject{Kind: favorites.KindStation}
	found := &directory.Station{UUID: "u", Name: "dublab", URL: "https://dublab.example/live"}

	f := NewFavorites(lib, fakeStations{}, &marks, now(t))
	f.Land(f.Toggle(&sub, found)())
	eight := favorites.FromStation(&stations.Station{ID: 8})
	assert.True(t, marks.is(eight.Key()))

	taken := NewFavorites(lib, fakeStations{err: stations.ErrExists}, &marks, now(t))
	assert.Equal(t, ask.ToastMsg{Err: nil, Title: caption.StationKept, Body: "dublab", Kind: ask.Info},
		taken.Toggle(&sub, found)())

	none := NewFavorites(lib, nil, &marks, now(t))
	cmd, _ := none.Land(none.Toggle(&sub, found)())
	assert.Equal(t, favoriteFailedTitle, asks(cmd)[0].(ask.ToastMsg).Title) //nolint:forcetypeassert // The ask is the toast.
}

// TestFavoritesFails covers a change that fails, which requests the error toast that points at the
// log and leaves the marks, and the marks and favorites gofi does not keep, which change nothing.
func TestFavoritesFails(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: errFake, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	row := favorites.Subject{Kind: favorites.KindArtist}
	row.Artist = catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}

	cmd, ok := f.Land(f.Toggle(&row, nil)())
	require.True(t, ok)
	assert.Equal(t, []tea.Msg{ask.ToastMsg{
		Err: errFake, Title: favoriteFailedTitle, Body: ask.FailureBody(nil), Kind: ask.Error,
	}}, asks(cmd))
	fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Artist: row.Artist, Kind: favorites.KindArtist})
	require.NoError(t, err)
	assert.False(t, marks.is(fav.Key()))

	removed, _ := f.Land(f.Remove([]favorites.Favorite{fav})())
	require.ErrorIs(t, asks(removed)[0].(ask.ToastMsg).Err, errFake) //nolint:forcetypeassert // The ask is the toast.

	_, ok = f.Land(tea.FocusMsg{})
	assert.False(t, ok, "another message is left alone")

	kept := NewFavorites(nil, nil, &marks, now(t))
	assert.Nil(t, kept.Toggle(&row, nil), "gofi keeps no favorites")
	assert.Nil(t, kept.Remove([]favorites.Favorite{{}}))
}

// TestFavoriteOf covers the favorite each kind of subject resolves to. The subjects are a play of a
// track, a play of a station by its ID, a station gone since, a listed station, an artist, and one
// of no kind.
func TestFavoriteOf(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	favs, kept := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat)), stations.NewLibrary(db)

	station, err := kept.AddStation(ctx, "NTS Radio 1", "https://nts.example/1", stations.Details{})
	require.NoError(t, err)

	track := library.PlayItem(&history.Play{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Started: time.Now()})

	row := favorites.Subject{Kind: favorites.KindTrack}
	row.Play = new(library.PlayItem(&history.Play{Source: track.Source, Ref: track.Ref, Title: track.Title}))

	fav, err := favorites.Resolve(ctx, favs, kept, &row)
	require.NoError(t, err)
	assert.Equal(t, favorites.Key{Source: source.LocalKey, Ref: "/music/a.flac", Kind: favorites.KindTrack}, fav.Key())

	row = favorites.Subject{Kind: favorites.KindStation}
	row.Play = new(library.PlayItem(&history.Play{Source: source.RadioKey, Ref: "1", Title: station.Name}))

	fav, err = favorites.Resolve(ctx, favs, kept, &row)
	require.NoError(t, err)
	want := favorites.FromStation(&stations.Station{ID: station.ID})
	assert.Equal(t, want.Key(), fav.Key())

	row.Play.Ref = "99"
	_, err = favorites.Resolve(ctx, favs, kept, &row)
	require.ErrorIs(t, err, stations.ErrGone)

	listed := favorites.Subject{Kind: favorites.KindStation}
	listed.Station = &stations.Station{ID: station.ID, Name: station.Name}

	fav, err = favorites.Resolve(ctx, favs, kept, &listed)
	require.NoError(t, err)
	assert.Equal(t, station.Name, fav.Title)

	artist := favorites.Subject{Kind: favorites.KindArtist}
	artist.Artist = catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}

	fav, err = favorites.Resolve(ctx, favs, kept, &artist)
	require.NoError(t, err)
	assert.Equal(t, favorites.KindArtist, fav.Kind)

	unknown := favorites.Subject{Kind: favorites.Kind(9)}

	_, err = favorites.Resolve(ctx, favs, kept, &unknown)
	require.EqualError(t, err, "a favorite is a track, an album, an artist or a station")
}
