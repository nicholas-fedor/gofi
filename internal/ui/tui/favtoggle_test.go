// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// toastTitles returns the titles of the toasts that show.
func toastTitles(m *Model) []string {
	titles := make([]string, 0, len(m.view.toasts.Shown()))
	for _, each := range m.view.toasts.Shown() {
		titles = append(titles, each.Title+" | "+each.Body)
	}

	return titles
}

// TestToggleFavorite covers the favorite key on the row under the cursor: on an album of the
// Albums tab, then on a track of its detail, which marks it and says so, and again, which unmarks
// it, each followed at once by its mark.
func TestToggleFavorite(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.files.tracks = designtest.DetailTracks()
	album := r.files.listing[2]
	drain(t, r.m, clickAlbums(t, r.m.view.albums, albumsview.RowZone{Index: 2}))

	r.key(t, "*")

	found, err := r.favs.Is(t.Context(), []favorites.Key{albumMark(&album)})
	require.NoError(t, err)
	assert.True(t, found[albumMark(&album)])
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | "+album.Title+" · "+album.Artist)
	assert.Contains(t, splitFrame(r.m)[fullTop+5], "* "+album.Title)

	r.key(t, keymap.Enter)
	require.NotNil(t, r.m.view.detail)
	assert.Contains(t, splitFrame(r.m)[fullTop+2], album.Title+" *", "the detail marks a favorite album")

	r.key(t, "*")

	angel := r.files.tracks[0]
	assert.True(t, r.m.view.marks.track(&angel))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Angel · Massive Attack")

	r.key(t, "*")

	assert.False(t, r.m.view.marks.track(&angel))
	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | Angel · Massive Attack")

	page, err := r.favs.List(t.Context(), favorites.AnyKind, sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Len(t, page.Items, 1, "the album stays, the track goes")
}

// TestToggleFavoritePlaying covers the favorite key in the Now playing view, which marks what
// plays, a radio stream as its station, and the Radio view, whose favorite stations list first.
func TestToggleFavoritePlaying(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	_, err := stations.Add(t.Context(), r.db, "dublab", "https://dublab.example/stream")
	require.NoError(t, err)

	groove, err := stations.Add(t.Context(), r.db, "Groove Salad", "https://groove.example/stream")
	require.NoError(t, err)

	item := stations.Item(groove.Name, groove.URL, "MP3", 128)
	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	r.key(t, "o")
	require.True(t, r.m.view.nowPlaying.Open)
	r.key(t, "*")

	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Groove Salad")
	assert.True(t, r.m.view.marks.playingIs(&item))

	r.key(t, "o")
	r.key(t, tabRadio.key())
	listed := r.m.view.radio.Stations()
	require.Len(t, listed, 2)
	assert.Equal(t, "Groove Salad", listed[0].Name, "a favorite station lists first")
	assert.True(t, listed[0].Favorite)

	_, moved := r.m.view.radio.Key(keymap.Down)
	require.True(t, moved)
	r.key(t, "*")

	listed = r.m.view.radio.Stations()
	assert.True(t, listed[0].Favorite && listed[1].Favorite)

	focused, ok := r.m.view.radio.Focused()
	require.True(t, ok)
	assert.Equal(t, "dublab", focused.Name, "the cursor keeps its station")
}

// TestToggleFavoriteFails covers a favorite that cannot change, which the error toast reports, and
// a model with no row under the cursor, which does nothing.
func TestToggleFavoriteFails(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	require.NoError(t, r.db.Close())

	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastFavoriteFailedTitle+" | "+toast.LogBody)

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.toggleFavorite(), "gofi keeps no favorites")
}

// TestFavoriteOf covers the favorite each kind of row is: a play of a track, a play of a station
// by its ID, a station gone since, a listed station, artist and track, and a row of no kind.
func TestFavoriteOf(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	ctx := t.Context()

	station, err := stations.Add(ctx, r.db, "NTS Radio 1", "https://nts.example/1")
	require.NoError(t, err)

	track := playItem(&history.Play{Source: sources.LocalKey, Ref: "/music/a.flac", Title: "A", Started: time.Now()})

	row := rowOf(favorites.KindTrack)
	row.play = &history.Play{Source: track.Source, Ref: track.Ref, Title: track.Title}

	fav, err := favoriteOf(ctx, r.favs, r.db, &row)
	require.NoError(t, err)
	assert.Equal(t, favorites.Key{Source: sources.LocalKey, Ref: "/music/a.flac", Kind: favorites.KindTrack}, fav.Key())

	row = rowOf(favorites.KindStation)
	row.play = &history.Play{Source: sources.RadioKey, Ref: "1", Title: station.Name}

	fav, err = favoriteOf(ctx, r.favs, r.db, &row)
	require.NoError(t, err)
	assert.Equal(t, stationMark(station.ID), fav.Key())

	row.play.Ref = "99"
	_, err = favoriteOf(ctx, r.favs, r.db, &row)
	require.ErrorIs(t, err, errNoStation)

	_, err = stationWithID(ctx, nil, "1")
	require.ErrorIs(t, err, errNoStation, "no database finds no station")

	listed := rowOf(favorites.KindStation)
	listed.station = radio.Station{ID: station.ID, Name: station.Name, Added: station.Added}

	fav, err = listedFavorite(&listed)
	require.NoError(t, err)
	assert.Equal(t, station.Name, fav.Title)

	artist := rowOf(favorites.KindArtist)
	artist.artist = sources.Artist{Source: sources.LocalKey, Ref: "Air", Name: "Air"}

	fav, err = listedFavorite(&artist)
	require.NoError(t, err)
	assert.Equal(t, favorites.KindArtist, fav.Kind)

	_, err = listedFavorite(new(rowOf(favorites.Kind(9))))
	require.ErrorIs(t, err, favorites.ErrBadKind)
}
