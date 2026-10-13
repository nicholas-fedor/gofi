// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
)

// TestFavoriteMarks covers the marks on their own: a key never answered is no favorite, each key
// is asked about once a generation, an answer of an older generation or one that failed is
// dropped, the keys of a failed answer are asked again, a change to the favorites asks every key again while the answers so far keep showing,
// and the current item's mark lands only for the item asked about.
func TestFavoriteMarks(t *testing.T) {
	t.Parallel()

	var marks favoriteMarks

	track := localTrack("Angel")
	key := trackMark(track.Source, track.Ref)

	assert.False(t, marks.is(key))
	assert.Equal(t, []favorites.Key{key}, marks.unasked([]favorites.Key{key, key}))
	assert.Empty(t, marks.unasked([]favorites.Key{key}), "a key is asked about once a generation")

	marks.land(&marksMsg{err: nil, found: map[favorites.Key]bool{key: true}, keys: []favorites.Key{key}, gen: 0})
	assert.True(t, marks.track(&track))

	marks.changed()
	assert.True(t, marks.is(key), "the answers keep showing after a change")
	assert.Equal(t, []favorites.Key{key}, marks.unasked([]favorites.Key{key}), "a change asks again")

	marks.land(&marksMsg{err: nil, found: nil, keys: []favorites.Key{key}, gen: 0})
	assert.True(t, marks.is(key), "an answer from before the change is dropped")

	assert.Empty(t, marks.unasked([]favorites.Key{key}), "a key being asked about is not asked again")

	marks.land(&marksMsg{err: errors.New("boom"), found: nil, keys: []favorites.Key{key}, gen: 1})
	assert.True(t, marks.is(key), "a failed answer is dropped")
	assert.Equal(t, []favorites.Key{key}, marks.unasked([]favorites.Key{key}), "a failed key is asked again")

	marks.land(&marksMsg{err: nil, found: nil, keys: []favorites.Key{key}, gen: 1})
	assert.False(t, marks.is(key))

	item := track.Item()
	marks.playing = playingMark{source: item.Source, ref: item.Ref, gen: 1, asking: true, favorite: false}

	marks.landPlaying(&playingMarkMsg{err: nil, source: item.Source, ref: "other", gen: 1, favorite: true})
	assert.False(t, marks.playingIs(&item), "an answer for another item is dropped")

	marks.landPlaying(&playingMarkMsg{err: nil, source: item.Source, ref: item.Ref, gen: 1, favorite: true})
	assert.True(t, marks.playingIs(&item))
	assert.False(t, marks.playing.asking)

	assert.Equal(t, favorites.Key{Source: radio.Name, Ref: "7", Kind: favorites.KindStation}, stationMark(7))
}

// TestLoadMarks covers the marks following what the views hold: the Albums tab's favorite album
// and the current item, a favorite, are marked once the favorites answer, in the list and after
// the player's title, and a change to the favorites made by a command marks them again.
func TestLoadMarks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	album := r.files.listing[1]
	r.favor(t, favorites.FromAlbum(&album))

	angel := localTrack("Angel")
	item := angel.Item()
	fav, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: item, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))

	assert.True(t, r.m.view.marks.is(albumMark(&album)))
	assert.True(t, r.m.view.marks.playingIs(&item))

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop+4], "* "+album.Title)
	assert.Contains(t, plainFrame(r.m), "Angel *")

	_, err = r.favs.Remove(t.Context(), albumMark(&album))
	require.NoError(t, err)
	drain(t, r.m, send(r.m, favoritesChangedMsg{}))

	assert.False(t, r.m.view.marks.is(albumMark(&album)), "a change by a command marks the rows again")
	assert.NotContains(t, splitFrame(r.m)[fullTop+4], "* "+album.Title)
}

// TestLoadMarksWithout covers a model whose gofi keeps no favorites, which asks nothing, and the
// current item of a source the favorites keep nothing of, such as a stream of no station, which
// is no favorite.
func TestLoadMarksWithout(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	assert.Nil(t, m.loadMarks())

	r := newListsRig(t)
	stream := stationItem("Dead Air", "https://dead.example/air", "MP3", 128)

	drain(t, r.m, send(r.m, stateMsg(playback.State{
		Queue: []playback.Entry{{Item: stream, ID: 1}}, Current: 1, Status: playback.StatusPlaying, Volume: 1,
	})))
	assert.False(t, r.m.view.marks.playingIs(&stream))
	assert.Nil(t, r.m.askPlaying(r.favs), "the item is asked about once")

	drain(t, r.m, send(r.m, stateMsg(playback.State{Volume: 1})))
	assert.Empty(t, r.m.view.marks.playing.source, "nothing current clears the mark")
}

// TestWantedMarks covers the keys the views ask about: the Albums tab's albums, an album detail's
// album and tracks, and a playlist's tracks but not its row, which is no album.
func TestWantedMarks(t *testing.T) {
	t.Parallel()

	album := sources.Album{Source: local.Name, Ref: "al", Title: "Mezzanine"}
	track := localTrack("Angel")
	detail := &albumDetailState{album: album, tracks: []sources.Track{track}}

	assert.Equal(t, []favorites.Key{albumMark(&album), trackMark(track.Source, track.Ref)}, detailKeys(nil, detail))

	detail.playlist = true
	assert.Equal(t, []favorites.Key{trackMark(track.Source, track.Ref)}, detailKeys(nil, detail))
	assert.Nil(t, detailKeys(nil, nil))

	r := newListsRig(t)
	pressAndLoad(t, r.m, keyCode(tea.KeyEnter))

	wanted := r.m.wantedMarks()
	assert.Contains(t, wanted, albumMark(&r.files.listing[0]))
	assert.Contains(t, wanted, albumMark(&r.m.view.shelf.detail.album))
}
