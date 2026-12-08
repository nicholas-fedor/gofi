// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/stations/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestLibraryStations covers listing the stations by name. The details the user gave and the
// stream reported are filled in, and the rest are blank. It also covers a closed store failing
// the listing.
func TestLibraryStations(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db)

	none, err := lib.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = NewLibrary(db).AddStation(t.Context(), "KEXP 90.3", "https://kexp.example/stream", Details{Genre: "Indie / alternative", Country: "us"})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(t.Context(), "FIP", "https://fip.example/stream.mp3", Details{})
	require.NoError(t, err)

	require.NoError(t, fill(t.Context(), db, "https://kexp.example/stream", audio.Live{
		Name: "KEXP", Genre: "Eclectic", Description: "Where the music matters",
		Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 160}, Variable: false, ICY: true,
	}))

	rows, err := lib.Stations(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, 2)

	for i := range rows {
		assert.Positive(t, rows[i].ID, "a station keeps its ID")
		assert.False(t, rows[i].Added.IsZero(), "a station keeps when it was added")

		rows[i].ID, rows[i].Added = 0, time.Time{}
	}

	assert.Equal(t, "FIP", rows[0].Name)
	assert.Empty(t, rows[0].Codec)
	assert.Equal(t, "KEXP 90.3", rows[1].Name)
	assert.Equal(t, "Indie / alternative", rows[1].Genre, "the user's genre stays over the stream's")
	assert.Equal(t, "AAC", rows[1].Codec)
	assert.Equal(t, "US", rows[1].Country)
	assert.Equal(t, 160, rows[1].Kbps)

	require.NoError(t, db.Close())

	_, err = lib.Stations(t.Context())
	require.Error(t, err, "a closed store fails the listing")
}

// TestLibraryEdits covers changing a station, removing it, and the refusals the stations make.
func TestLibraryEdits(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db)
	ctx := t.Context()

	_, err := lib.AddStation(ctx, "NTS 1", "https://stream-relay-geo.ntslive.net/stream", Details{})
	require.NoError(t, err)
	_, err = lib.UpdateStation(ctx, "NTS 1", Change{
		Name: "NTS Radio 1", URL: "https://stream-relay-geo.ntslive.net/stream", Genre: "Eclectic", Country: "gb",
	})
	require.NoError(t, err)

	changed, err := Find(ctx, db, "NTS Radio 1")
	require.NoError(t, err)
	assert.Equal(t, "GB", changed.Country)

	_, err = lib.UpdateStation(ctx, "NTS 1", Change{Name: "x", URL: "https://x.example"})
	require.ErrorIs(t, err, ErrNoStation)
	require.NoError(t, lib.RemoveStation(ctx, "NTS Radio 1"))
	require.ErrorIs(t, lib.RemoveStation(ctx, "NTS Radio 1"), ErrNoStation)
}

// TestLibraryImport covers importing a playlist:
//   - reading one named under ~, as the Import dialog takes it.
//   - adding its stations, except those whose name an added station already has.
//   - a missing file.
//   - a read after its context ended.
func TestLibraryImport(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(openStore(t))
	ctx := t.Context()

	// The playlist is in the test home, where a ~ path finds it. Each test gets its own.
	name := "stations-" + t.Name() + ".m3u"
	path := filepath.Join(xdg.Home, name)
	playlist := "#EXTM3U\n#EXTINF:-1,FIP\nhttps://icecast.radiofrance.fr/fip-hifi.aac\n" +
		"#EXTINF:-1,KEXP 90.3\nhttps://kexp.streamguys1.com/kexp160.aac\n"

	require.NoError(t, os.WriteFile(path, []byte(playlist), 0o600))
	t.Cleanup(func() { _ = os.Remove(path) })

	found, err := lib.ReadPlaylist(ctx, " ~/"+name+" ")
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, Entry{Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-hifi.aac"}, found[0])

	_, err = lib.AddStation(ctx, "FIP", "https://fip.example/other", Details{})
	require.NoError(t, err)

	tally, err := lib.ImportStations(ctx, found)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	_, err = lib.ReadPlaylist(ctx, "~/missing-"+name)
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = lib.ReadPlaylist(ctx, "")
	require.Error(t, err)

	done, cancel := context.WithCancel(ctx)
	cancel()

	_, err = lib.ReadPlaylist(done, "~/"+name)
	require.ErrorIs(t, err, context.Canceled)
}

// TestLibraryFindAndKeep covers finding a kept station by its ID. It also covers keeping a
// station found elsewhere, which the library adds once and finds after.
func TestLibraryFindAndKeep(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(openStore(t))
	ctx := t.Context()
	entry := Entry{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"}

	kept, err := lib.Keep(ctx, &entry, Details{})
	require.NoError(t, err)
	assert.Equal(t, entry.URL, kept.URL)

	again, err := lib.Keep(ctx, &entry, Details{})
	require.NoError(t, err)
	assert.Equal(t, kept, again, "a kept station is found, not added again")

	found, err := lib.Find(ctx, strconv.FormatInt(kept.ID, 10))
	require.NoError(t, err)
	assert.Equal(t, kept, found)
}

// TestFindID covers finding a station by its ID, as a play names it:
//   - a station the user keeps.
//   - an ID no station has.
//   - a ref that is no ID.
//   - no database.
func TestFindID(t *testing.T) {
	t.Parallel()

	lib := NewLibrary(openStore(t))
	ctx := t.Context()

	added, err := lib.AddStation(ctx, "NTS Radio 1", "https://nts.example/1", Details{})
	require.NoError(t, err)

	found, err := lib.Find(ctx, strconv.FormatInt(added.ID, 10))
	require.NoError(t, err)
	assert.Equal(t, added, found)

	_, err = lib.Find(ctx, "99")
	require.ErrorIs(t, err, ErrGone)

	_, err = lib.Find(ctx, "nts")
	require.ErrorIs(t, err, ErrGone)

	_, err = NewLibrary(nil).Find(ctx, "1")
	require.ErrorIs(t, err, ErrGone, "no database keeps no station")
}

// TestLibraryChanges covers the changes the library tells of:
//   - adding a station with its details.
//   - importing a playlist, with a name taken left out.
//   - changing a station.
//   - removing one.
//
// An import that adds nothing and a refusal tell nothing.
func TestLibraryChanges(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()
	told := 0
	lib := NewLibrary(db)
	lib.OnChange(func() { told++ })

	station, err := lib.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		Details{Genre: "Ambient", Country: "us"})
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", station.Name)
	assert.Equal(t, "US", station.Country)

	_, err = lib.AddStation(ctx, "Groove Salad", "https://ice.somafm.com/x", Details{})
	require.ErrorIs(t, err, ErrExists)

	entries := []Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	tally, err := lib.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	tally, err = lib.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 0, Skipped: 2}, tally)

	_, err = lib.UpdateStation(ctx, "Drone Zone", Change{
		Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-256-mp3", Genre: "Ambient", Country: "",
	})
	require.NoError(t, err)
	require.NoError(t, lib.RemoveStation(ctx, "Drone Zone"))
	require.ErrorIs(t, lib.RemoveStation(ctx, "Drone Zone"), ErrNoStation)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, 4, told)
}

// TestLibraryStation covers a station becoming a radio item played from its stream URL, as the
// Radio view plays it. The item has the codec and bitrate its stream reported. It also covers a
// station that does not exist.
func TestLibraryStation(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	lib := NewLibrary(db)

	const groove = "https://ice.somafm.com/groovesalad-128-mp3"

	_, err := NewLibrary(db).AddStation(t.Context(), "Groove Salad", groove, Details{})
	require.NoError(t, err)

	item, err := lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, source.RadioKey, item.Source)
	assert.Equal(t, groove, item.Ref)
	assert.Equal(t, "Groove Salad", item.Title)
	assert.Equal(t, audio.Format{}, item.Format, "nothing is known of the stream before it plays")

	require.NoError(t, fill(t.Context(), db, groove, audio.Live{
		Name: "", Genre: "", Description: "",
		Format: audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128}, Variable: false, ICY: true,
	}))

	item, err = lib.Station(t.Context(), "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, Item("Groove Salad", groove, "MP3", "", 128), item)

	_, err = lib.Station(t.Context(), "nope")
	require.ErrorIs(t, err, ErrNoStation)
}

// TestLibraryKeep covers keeping a station found in a directory:
//   - one the user added already is found without a change.
//   - one they did not add is added, with a change told.
//   - a name another station has is refused.
//   - a lookup that fails says so.
func TestLibraryKeep(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()
	told := 0
	lib := NewLibrary(db)

	kept, err := lib.AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	lib.OnChange(func() { told++ })

	var none Details

	found, err := lib.Keep(ctx, &Entry{Name: "Groove Salad", URL: kept.URL}, none)
	require.NoError(t, err)
	assert.Equal(t, kept, found)
	assert.Zero(t, told, "a station the user added already changes nothing")

	entry := Entry{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"}

	added, err := lib.Keep(ctx, &entry, none)
	require.NoError(t, err)
	assert.Equal(t, entry.URL, added.URL)
	assert.Equal(t, entry.Name, added.Name)
	assert.Equal(t, 1, told)

	_, err = lib.Keep(ctx, &Entry{Name: "Drone Zone", URL: "https://ice.somafm.com/x"}, none)
	require.ErrorIs(t, err, ErrExists)

	require.NoError(t, db.Close())

	_, err = lib.Keep(ctx, &entry, none)
	require.Error(t, err)
}

// TestPicksNote covers remembering a pick in lower case. It covers leaving out an ID that is not
// a UUID and an empty stream. It also covers a nil Picks remembering nothing.
func TestPicksNote(t *testing.T) {
	t.Parallel()

	picks := NewPicks()
	picks.Note(fipURL, strings.ToUpper(fipUUID))
	picks.Note(plainURL, "not-a-uuid")
	picks.Note("", fipUUID)

	assert.Equal(t, fipUUID, picks.id(fipURL))
	assert.Empty(t, picks.id(plainURL))
	assert.Empty(t, picks.id(""))

	var none *Picks

	assert.Empty(t, none.id(fipURL))
}

// TestPicksBound covers Picks keeping at most 256 stations. A pick of a stream it knows takes no
// room.
func TestPicksBound(t *testing.T) {
	t.Parallel()

	picks := NewPicks()
	for i := range maxPicks + 10 {
		picks.Note(fmt.Sprintf("https://radio.example/%d", i), fipUUID)
	}

	picks.Note("https://radio.example/0", fipUUID)

	assert.Len(t, picks.ids, maxPicks)
}

// TestSendClicksPicks covers a click for the start of a station played from the directory
// without being added, which picks remembers. A station neither added from the directory nor
// picked sends nothing.
func TestSendClicksPicks(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Plain", plainURL, Details{})
	require.NoError(t, err)

	picks := NewPicks()
	picks.Note(fipURL, fipUUID)

	states := make(chan playback.State, 4)
	for _, state := range []playback.State{playing(3, playback.StatusPlaying), playing(2, playback.StatusPlaying)} {
		states <- state
	}

	close(states)

	player := playbackmocks.NewMockSubscriber(t)
	player.EXPECT().Subscribe(mock.Anything).Return((<-chan playback.State)(states), nil).Once()

	clicker := mocks.NewMockClicker(t)
	clicker.EXPECT().Click(mock.Anything, fipUUID).Return(nil).Once()

	log := zerolog.Nop()

	SendClicks(ctx, db, player, clicker, picks, clicksOn(t), &log)
}
