// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package marks

import (
	"context"
	"errors"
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
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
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

// The fakes stand in for the favorites and the stations.
var (
	_ Library  = (*fakeLibrary)(nil)
	_ Stations = fakeStations{}
)

// errFake is the failure the fakes return when a test asks them to fail.
var errFake = errors.New("fake failure")

// Current returns the favorite of a queue item, a queued stream's being a station's.
func (*fakeLibrary) Current(_ context.Context, item *queue.Item, kind favorites.Kind) (favorites.Favorite, error) {
	if item.Source == source.RadioKey {
		return favorites.FromStation(&stations.Station{ID: 9, Name: item.Title}), nil
	}

	return favorites.FromItem(item, kind)
}

// Toggle marks a favorite, or unmarks it when it is one.
func (l *fakeLibrary) Toggle(_ context.Context, fav *favorites.Favorite) (bool, error) {
	if l.err != nil {
		return false, l.err
	}

	key := fav.Key()
	l.kept[key] = !l.kept[key]

	return l.kept[key], nil
}

// Remove unmarks a favorite.
func (l *fakeLibrary) Remove(_ context.Context, key favorites.Key) (bool, error) {
	was := l.kept[key]
	delete(l.kept, key)

	return was, l.err
}

// Find returns the station with an ID.
func (s fakeStations) Find(_ context.Context, ref string) (stations.Station, error) {
	return stations.Station{ID: 7, Name: "FIP " + ref}, s.err
}

// Keep returns the entry as a kept station.
func (s fakeStations) Keep(_ context.Context, entry *stations.Entry, _ stations.Details) (stations.Station, error) {
	return stations.Station{ID: 8, Name: entry.Name, URL: entry.URL}, s.err
}

// now runs work at once, under the test's context.
func now(t *testing.T) ask.Run {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// asks runs the commands of a batch and returns what they deliver.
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

// TestFavoritesToggle covers the favorite key on a row: the change marks it and its mark follows
// as it lands, with a toast that names it and the views asked to list the favorites again. A
// second press unmarks it. A queued radio stream marks its station's stream too.
func TestFavoritesToggle(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	row := panel.RowOf(favorites.KindAlbum)
	row.Album = catalog.Album{Source: source.LocalKey, Ref: "mezzanine", Title: "Mezzanine", Artist: "Massive Attack"}
	fav := favorites.FromAlbum(&row.Album)
	key := fav.Key()

	cmd, ok := f.Land(f.Toggle(&row)())
	require.True(t, ok)
	assert.True(t, marks.Is(key))
	assert.Equal(t, []tea.Msg{
		panel.ToastMsg{Err: nil, Title: favoredTitle, Body: "Mezzanine · Massive Attack", Kind: toast.Info},
		panel.ChangedMsg{Kind: changes.KindFavorites},
	}, asks(cmd))

	cmd, _ = f.Land(f.Toggle(&row)())
	assert.False(t, marks.Is(key))
	assert.Equal(t, unfavoredTitle, asks(cmd)[0].(panel.ToastMsg).Title) //nolint:forcetypeassert // The first ask is the toast.

	stream := panel.RowOf(favorites.KindTrack)
	stream.Item = &queue.Item{Source: source.RadioKey, Ref: "https://fip.example/hifi", Title: "FIP"}

	f.Land(f.Toggle(&stream)())
	assert.True(t, marks.Is(favorites.StreamKey("https://fip.example/hifi")))
}

// TestFavoritesFound covers a station Browse found: it is kept and marked in one step, and one
// whose name another station has says so in a toast.
func TestFavoritesFound(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: nil, kept: map[favorites.Key]bool{}}
	found := panel.RowOf(favorites.KindStation)
	found.Found = &directory.Station{UUID: "u", Name: "dublab", URL: "https://dublab.example/live"}

	f := NewFavorites(lib, fakeStations{}, &marks, now(t))
	f.Land(f.Toggle(&found)())
	assert.True(t, marks.Is(favorites.StationKey(8)))

	taken := NewFavorites(lib, fakeStations{err: stations.ErrExists}, &marks, now(t))
	assert.Equal(t, panel.ToastMsg{Err: nil, Title: caption.StationKept, Body: "dublab", Kind: toast.Info},
		taken.Toggle(&found)())

	none := NewFavorites(lib, nil, &marks, now(t))
	cmd, _ := none.Land(none.Toggle(&found)())
	assert.Equal(t, favoriteFailedTitle, asks(cmd)[0].(panel.ToastMsg).Title) //nolint:forcetypeassert // The ask is the toast.
}

// TestFavoritesFails covers a change that fails, which asks for the error toast that points at
// the log and leaves the marks, and favorites gofi does not keep, which change nothing.
func TestFavoritesFails(t *testing.T) {
	t.Parallel()

	marks := New()
	lib := &fakeLibrary{err: errFake, kept: map[favorites.Key]bool{}}
	f := NewFavorites(lib, fakeStations{}, &marks, now(t))

	row := panel.RowOf(favorites.KindArtist)
	row.Artist = catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}

	cmd, ok := f.Land(f.Toggle(&row)())
	require.True(t, ok)
	assert.Equal(t, []tea.Msg{panel.ToastMsg{
		Err: errFake, Title: favoriteFailedTitle, Body: toast.LogBody, Kind: toast.Error,
	}}, asks(cmd))
	fav := favorites.FromArtist(&row.Artist)
	assert.False(t, marks.Is(fav.Key()))

	removed, _ := f.Land(f.Remove(fav)())
	require.ErrorIs(t, asks(removed)[0].(panel.ToastMsg).Err, errFake) //nolint:forcetypeassert // The ask is the toast.

	_, ok = f.Land(tea.FocusMsg{})
	assert.False(t, ok, "another message is left alone")

	kept := NewFavorites(nil, nil, &marks, now(t))
	assert.Nil(t, kept.Toggle(&row), "gofi keeps no favorites")
	assert.Nil(t, kept.Remove(favorites.Favorite{}))
}

// TestFavoriteOf covers the favorite each kind of row is: a play of a track, a play of a station
// by its ID, a station gone since, a listed station, artist and track, and a row of no kind.
func TestFavoriteOf(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	favs, kept := favorites.NewLibrary(db), stations.NewLibrary(db)

	station, err := kept.AddStation(ctx, "NTS Radio 1", "https://nts.example/1", stations.Details{})
	require.NoError(t, err)

	track := library.PlayItem(&history.Play{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Started: time.Now()})

	row := panel.RowOf(favorites.KindTrack)
	row.Play = &history.Play{Source: track.Source, Ref: track.Ref, Title: track.Title}

	fav, err := favorites.Resolve(ctx, favs, kept, new(row.Subject()))
	require.NoError(t, err)
	assert.Equal(t, favorites.Key{Source: source.LocalKey, Ref: "/music/a.flac", Kind: favorites.KindTrack}, fav.Key())

	row = panel.RowOf(favorites.KindStation)
	row.Play = &history.Play{Source: source.RadioKey, Ref: "1", Title: station.Name}

	fav, err = favorites.Resolve(ctx, favs, kept, new(row.Subject()))
	require.NoError(t, err)
	assert.Equal(t, favorites.StationKey(station.ID), fav.Key())

	row.Play.Ref = "99"
	_, err = favorites.Resolve(ctx, favs, kept, new(row.Subject()))
	require.ErrorIs(t, err, stations.ErrGone)

	listed := panel.RowOf(favorites.KindStation)
	listed.Station = &stations.Station{ID: station.ID, Name: station.Name}

	fav, err = favorites.Resolve(ctx, favs, kept, new(listed.Subject()))
	require.NoError(t, err)
	assert.Equal(t, station.Name, fav.Title)

	artist := panel.RowOf(favorites.KindArtist)
	artist.Artist = catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}

	fav, err = favorites.Resolve(ctx, favs, kept, new(artist.Subject()))
	require.NoError(t, err)
	assert.Equal(t, favorites.KindArtist, fav.Kind)

	unknown := panel.RowOf(favorites.Kind(9))

	_, err = favorites.Resolve(ctx, favs, kept, new(unknown.Subject()))
	require.ErrorIs(t, err, favorites.ErrBadKind)
}
