// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// server is the key of the source the tests copy.
const server = "subsonic:1"

// newStore returns the mirror over an empty database, with the database.
//
// Parameters:
//   - t: the test, which closes the database when it ends.
//
// Returns:
//   - *Store: the mirror.
//   - *store.Store: the database.
func newStore(t *testing.T) (*Store, *store.Store) {
	t.Helper()

	db := storetest.Open(t)

	return New(db), db
}

// albumsOf returns the albums of a made-up server. Each of its artists has 4 albums, with years
// from 1990 and each added a second after the one before.
//
// Parameters:
//   - artists: how many artists.
//
// Returns:
//   - []catalog.Album: the albums.
func albumsOf(artists int) []catalog.Album {
	albums := make([]catalog.Album, 0, 4*artists)

	for a := range artists {
		for n := range 4 {
			i := a*4 + n

			albums = append(albums, catalog.Album{
				Added: time.Unix(int64(1000+i), 0), Source: server, Ref: fmt.Sprintf("al-%02d", i),
				Title: fmt.Sprintf("Album %02d", i), Artist: fmt.Sprintf("Artist %d", a),
				ArtistRef: fmt.Sprintf("ar-%d", a), Genre: []string{"Rock", "Jazz"}[i%2], Year: 1990 + i,
				Tracks: 3, Duration: time.Duration(i+1) * time.Minute,
			})
		}
	}

	return albums
}

// tracksOf returns 3 tracks for each album, numbered on one disc, with titles that sort apart from
// the albums' order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []catalog.Track: the tracks.
func tracksOf(albums []catalog.Album) []catalog.Track {
	tracks := make([]catalog.Track, 0, 3*len(albums))

	for i := range albums {
		album := &albums[i]

		for n := 1; n <= 3; n++ {
			tracks = append(tracks, catalog.Track{
				Source: server, Ref: fmt.Sprintf("%s-tr-%d", album.Ref, n),
				Title: fmt.Sprintf("Song %d of %s", 4-n, album.Title), Artist: album.Artist, ArtistRef: album.ArtistRef,
				Album: album.Title, AlbumRef: album.Ref, Genre: album.Genre,
				Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Bitrate: 900},
				Gain:   audio.Gain{TrackGain: -6.5, TrackGainKnown: true},
				Year:   album.Year, Disc: 1, Number: n, Duration: time.Duration(n) * time.Minute,
			})
		}
	}

	return tracks
}

// added is when the server of the tests added its first track.
var added = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)

// datedOf returns tracks with when their server added each, a minute apart, the last track the
// newest. Every fifth track has no time.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []catalog.DatedTrack: the tracks with their times.
func datedOf(tracks []catalog.Track) []catalog.DatedTrack {
	dated := make([]catalog.DatedTrack, 0, len(tracks))

	for i := range tracks {
		when := added.Add(time.Duration(i) * time.Minute)
		if i%5 == 4 {
			when = time.Time{}
		}

		dated = append(dated, catalog.DatedTrack{Added: when, Track: tracks[i]})
	}

	return dated
}

// copied writes whole copies of a source's albums and tracks into the mirror, handing the albums
// over last first.
//
// Parameters:
//   - t: the test.
//   - s: the mirror.
//   - key: the key of the source.
//   - albums: the albums, the newest last.
//   - tracks: the tracks.
func copied(t *testing.T, s *Store, key string, albums []catalog.Album, tracks []catalog.Track) {
	t.Helper()

	fill, err := s.Fill(t.Context(), source.Origin{Key: key}, Albums)
	require.NoError(t, err)
	newestFirst := slices.Clone(albums)
	slices.Reverse(newestFirst)

	require.NoError(t, fill.Albums(t.Context(), newestFirst))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	fill, err = s.Fill(t.Context(), source.Origin{Key: key}, Tracks)
	require.NoError(t, err)
	require.NoError(t, fill.Tracks(t.Context(), datedOf(tracks)))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))
}

// rowsIn counts the rows of one of the mirror's tables.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - table: the table.
//
// Returns:
//   - int: the rows.
func rowsIn(t *testing.T, db *store.Store, table string) int {
	t.Helper()

	var n int

	require.NoError(t, db.Read().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n))

	return n
}

// TestNoCopy covers a source the mirror has no whole copy of. Every listing and its state fail with
// ErrNoCopy, even while a copy is being written.
func TestNoCopy(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	c := s.Catalog(source.Origin{Key: server})

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), albumsOf(1)))

	_, err = c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, ErrNoCopy)

	_, err = c.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, ErrNoCopy)

	_, err = c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, ErrNoCopy)

	_, err = s.State(t.Context(), source.Origin{Key: server}, Albums)
	require.ErrorIs(t, err, ErrNoCopy)
}

// TestCopyStaysUntilDone covers a new copy written beside the one the listings read.
//
// The listings read the old copy until the new one is done and then the new one, and the old one's
// rows are gone. What an unfinished copy left behind goes when the next copy starts.
func TestCopyStaysUntilDone(t *testing.T) {
	t.Parallel()

	s, db := newStore(t)
	now := time.Unix(5000, 0)
	s.now = func() time.Time {
		now = now.Add(time.Second)

		return now
	}

	copied(t, s, server, albumsOf(3), nil)

	c := s.Catalog(source.Origin{Key: server})

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), albumsOf(1)))

	old, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 12, old.Total, "the listings read the copy before")

	abandoned, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	assert.Equal(t, 12, rowsIn(t, db, "mirror_albums"), "the unfinished copy's rows are gone")

	require.NoError(t, abandoned.Albums(t.Context(), albumsOf(2)))
	require.NoError(t, abandoned.Done(t.Context(), "scan 2", "digest 2"))

	fresh, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 8, fresh.Total, "the listings read the new copy")
	assert.Equal(t, 8, rowsIn(t, db, "mirror_albums"), "the copy before is gone")

	state, err := s.State(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	assert.Equal(t, State{Synced: now, Marker: "scan 2", Digest: "digest 2"}, state)
}

// TestSourcesStayApart covers two sources' copies. Neither lists the other's rows, and deleting those of one
// leaves the other's whole.
func TestSourcesStayApart(t *testing.T) {
	t.Parallel()

	s, db := newStore(t)
	albums := albumsOf(2)
	copied(t, s, server, albums, tracksOf(albums))
	copied(t, s, "plex:2", albums[:4], tracksOf(albums[:4]))

	other, err := s.Catalog(source.Origin{Key: "plex:2"}).Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 100})
	require.NoError(t, err)
	assert.Equal(t, 12, other.Total)
	assert.Equal(t, "plex:2", other.Items[0].Source, "a track carries the key of the source it was copied for")

	require.NoError(t, s.Prune(t.Context(), map[string]int64{"plex:2": 0}))

	_, err = s.Catalog(source.Origin{Key: server}).Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1})
	require.ErrorIs(t, err, ErrNoCopy)

	kept, err := s.Catalog(source.Origin{Key: "plex:2"}).Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 4, kept.Total)
	assert.Equal(t, 4, rowsIn(t, db, "mirror_albums"))
	assert.Equal(t, 12, rowsIn(t, db, "mirror_tracks"))

	require.NoError(t, s.Prune(t.Context(), nil))
	assert.Zero(t, rowsIn(t, db, "mirror_albums"), "no listed source keeps no copy")
	assert.Zero(t, rowsIn(t, db, "mirror_tracks"))
}

// TestRevisions covers a source that was edited to another server. Its listings ignore the copy made before the
// edit. That copy stays until it is deleted or the new server's copy is whole. An unfinished copy goes with it.
func TestRevisions(t *testing.T) {
	t.Parallel()

	s, db := newStore(t)
	before, after := source.Origin{Key: server, Revision: 1}, source.Origin{Key: server, Revision: 2}
	page := catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortName}

	first, err := s.Fill(t.Context(), before, Albums)
	require.NoError(t, err)
	require.NoError(t, first.Albums(t.Context(), albumsOf(1)))
	require.NoError(t, first.Done(t.Context(), "scan 1", "digest 1"))

	for _, from := range []source.Origin{after, {Key: server, Revision: 0}} {
		_, err = s.Catalog(from).Albums(t.Context(), page)
		require.ErrorIs(t, err, ErrNoCopy)
		_, err = s.State(t.Context(), from, Albums)
		require.ErrorIs(t, err, ErrNoCopy)
	}

	second, err := s.Fill(t.Context(), after, Albums)
	require.NoError(t, err)
	require.NoError(t, second.Albums(t.Context(), albumsOf(2)))
	require.NoError(t, second.Done(t.Context(), "scan 1", "digest 2"))

	_, err = s.Catalog(before).Albums(t.Context(), page)
	require.ErrorIs(t, err, ErrNoCopy, "the source as it was before the edit lists live")

	listed, err := s.Catalog(after).Albums(t.Context(), page)
	require.NoError(t, err)
	assert.Equal(t, 8, listed.Total)
	assert.Equal(t, 8, rowsIn(t, db, "mirror_albums"), "the new copy takes the old one's place")

	left, err := s.Fill(t.Context(), after, Tracks)
	require.NoError(t, err)
	require.NoError(t, left.Tracks(t.Context(), datedOf(tracksOf(albumsOf(1)))))

	require.NoError(t, s.Prune(t.Context(), map[string]int64{server: 2}))
	assert.Equal(t, 8, rowsIn(t, db, "mirror_albums"), "the copy of the listed revision stays")
	assert.Zero(t, rowsIn(t, db, "mirror_tracks"), "an unfinished copy goes")

	require.NoError(t, s.Prune(t.Context(), map[string]int64{server: 3}))
	assert.Zero(t, rowsIn(t, db, "mirror_albums"))
	assert.Zero(t, rowsIn(t, db, "mirror_state"))
}

// TestClosedStore covers each call reporting the database's failure.
func TestClosedStore(t *testing.T) {
	t.Parallel()

	s, db := newStore(t)
	albums := albumsOf(1)
	copied(t, s, server, albums, tracksOf(albums))

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)

	c := s.Catalog(source.Origin{Key: server})

	require.NoError(t, db.Close())

	_, err = c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1})
	require.Error(t, err)
	_, err = c.Albums(t.Context(), catalog.AlbumQuery{Artist: "ar-0", Offset: 0, Limit: 1})
	require.Error(t, err)
	_, err = c.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1})
	require.Error(t, err)
	_, err = c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 1})
	require.Error(t, err)
	_, err = s.State(t.Context(), source.Origin{Key: server}, Albums)
	require.Error(t, err)
	_, err = s.Fill(t.Context(), source.Origin{Key: server}, Tracks)
	require.Error(t, err)

	require.Error(t, fill.Albums(t.Context(), albums))
	require.Error(t, fill.Tracks(t.Context(), datedOf(tracksOf(albums))))
	require.Error(t, fill.Done(t.Context(), "", ""))
	require.Error(t, s.Prune(t.Context(), nil))
}
