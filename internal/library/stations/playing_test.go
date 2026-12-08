// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// grooveURL is the stream URL of the stations the tests add.
const grooveURL = "https://ice.somafm.com/groovesalad-128-mp3"

// errUnreachable is the failure of a station that does not answer.
var errUnreachable = errors.New("404 Not Found")

// The recorder is what the open path records live streams through.
var _ open.Recorder = (*Recorder)(nil)

// grooveReport is what the Groove Salad stream says about itself.
var grooveReport = audio.Live{
	Name:        "SomaFM: Groove Salad",
	Genre:       "Ambient Chill",
	Description: "Ambient beats & grooves",
	Format:      audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	Variable:    false,
	ICY:         true,
}

// TestIsStation covers a station's item, which is a station, and a track, which is not.
func TestIsStation(t *testing.T) {
	t.Parallel()

	station := Item("FIP", "https://fip.example/stream", "", "", 0)
	track := queue.Item{Source: source.LocalKey, Ref: "/m/a.flac"}

	assert.True(t, IsStation(&station))
	assert.False(t, IsStation(&track))
}

// TestPlaysStream covers a queue item playing a station from its stream address, and the zero
// item, which plays none.
func TestPlaysStream(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/stream", "", "", 0)

	assert.True(t, PlaysStream(&item, "https://fip.example/stream"))
	assert.False(t, PlaysStream(&item, "https://nts.example/stream"))

	var none queue.Item

	assert.False(t, PlaysStream(&none, ""), "the zero item plays no station")
}

// TestPlaysNamed covers a queue item playing a station by its name, as a favorite or a play
// names it, and an item of another source with the same title, which plays no station.
func TestPlaysNamed(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/stream", "", "", 0)
	track := queue.Item{Source: "local", Ref: "/m/fip.flac", Title: "FIP"}

	assert.True(t, PlaysNamed(&item, "FIP"))
	assert.False(t, PlaysNamed(&item, "NTS 1"))
	assert.False(t, PlaysNamed(&track, "FIP"), "a track titled as a station plays no station")
}

// TestFailed covers reading the stations out of a snapshot's error:
//   - a station alone.
//   - a track beside it.
//   - an entry that is not queued anymore.
//   - no error.
func TestFailed(t *testing.T) {
	t.Parallel()

	queued := queue.Entry{Item: Item("Talk Radio Europe", "https://example.com/tre", "", "", 0), ID: 900}
	angel := queue.Entry{
		Item: queue.Item{Track: catalog.Track{Source: "local", Ref: "a.flac", Title: "Angel"}}, ID: 901,
	}
	failure := &queue.PlayError{Err: errUnreachable, Op: "open", Title: "Talk Radio Europe", ID: queued.ID}

	station := playback.State{Queue: []queue.Entry{queued}, Err: failure}
	track := playback.State{
		Queue: []queue.Entry{queued, angel},
		Err:   errors.Join(failure, &queue.PlayError{Err: errUnreachable, Op: "open", Title: "Angel", ID: angel.ID}),
	}
	gone := playback.State{Queue: nil, Err: failure}
	none := playback.State{Queue: []queue.Entry{queued}, Err: nil}

	for name, tc := range map[string]struct {
		// st is the snapshot.
		st *playback.State
		// want are the failed stations' streams.
		want []string
		// alone is whether only stations failed.
		alone bool
	}{
		"station":  {st: &station, want: []string{"https://example.com/tre"}, alone: true},
		"tracks":   {st: &track, want: []string{"https://example.com/tre"}, alone: false},
		"unqueued": {st: &gone, want: []string{}, alone: false},
		"none":     {st: &none, want: []string{}, alone: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, alone := Failed(tc.st)
			assert.Equal(t, tc.want, streams)
			assert.Equal(t, tc.alone, alone)
		})
	}
}

// TestCurrent covers the current station:
//   - a radio item current, as the queue holds it, with the station's name as its title.
//   - a track current, which is no station.
//   - nothing current.
func TestCurrent(t *testing.T) {
	t.Parallel()

	station := queue.Entry{Item: Item("SomaFM · Groove Salad", grooveURL, "MP3", "", 128), ID: 7}
	track := queue.Entry{Item: queue.Item{Track: catalog.Track{Source: source.LocalKey, Ref: "a.flac"}}, ID: 8}
	queued := []queue.Entry{station, track}

	for name, tc := range map[string]struct {
		// st is the playback state.
		st *playback.State
		// want is the station's item.
		want queue.Item
		// ok is whether a station is current.
		ok bool
	}{
		"station": {st: &playback.State{Queue: queued, Current: station.ID}, want: station.Item, ok: true},
		"track":   {st: &playback.State{Queue: queued, Current: track.ID}, want: queue.Item{}, ok: false},
		"nothing": {st: &playback.State{Queue: queued, Current: 0}, want: queue.Item{}, ok: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			item, ok := Current(tc.st)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, item)
		})
	}
}

// TestFillKeepsUserDetails covers a report filling only the details still unknown:
//   - the genre and country the user gave stay.
//   - the codec, bitrate and description come from the stream.
//   - a second report changes nothing already filled.
//   - every station with the stream URL is filled.
func TestFillKeepsUserDetails(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Groove Salad", grooveURL, Details{Genre: "Ambient / downtempo", Country: "us"})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "Groove Salad again", grooveURL, Details{})
	require.NoError(t, err)

	require.NoError(t, fill(ctx, db, grooveURL, grooveReport))

	later := grooveReport
	later.Genre, later.Description = "Electronic", "Changed"
	later.Format.Codec, later.Format.Bitrate, later.Variable = "AAC", 64, true
	require.NoError(t, fill(ctx, db, grooveURL, later))

	user, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Ambient / downtempo", user.Genre, "the user's genre stays")
	assert.Equal(t, "US", user.Country)
	assert.Equal(t, "MP3", user.Codec)
	assert.Equal(t, 128, user.Kbps)
	assert.False(t, user.Variable)
	assert.Equal(t, "Ambient beats & grooves", user.Description, "the first report's description stays")

	plain, err := Find(ctx, db, "Groove Salad again")
	require.NoError(t, err)
	assert.Equal(t, "Ambient Chill", plain.Genre, "an unknown genre comes from the stream")
	assert.Empty(t, plain.Country, "streams do not report a country")
	assert.Equal(t, "MP3", plain.Codec)
}

// TestFillUnknownStaysUnknown covers a report that says nothing leaving every detail unknown, so
// a later report still fills them. Whether the bitrate varies is known only once the codec is.
func TestFillUnknownStaysUnknown(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Paradise", "https://radio.example/flac", Details{})
	require.NoError(t, err)

	silent := audio.Live{
		Name: "", Genre: "", Description: "", Variable: true, ICY: false,
		Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: -5},
	}
	require.NoError(t, fill(ctx, db, "https://radio.example/flac", silent))

	station, err := Find(ctx, db, "Paradise")
	require.NoError(t, err)
	assert.Zero(t, station.Kbps, "a bitrate that is not one stays unknown")
	assert.False(t, station.Variable)

	lossless := silent
	lossless.Format.Codec, lossless.Format.Bitrate = "FLAC", 900
	require.NoError(t, fill(ctx, db, "https://radio.example/flac", lossless))

	station, err = Find(ctx, db, "Paradise")
	require.NoError(t, err)
	assert.Equal(t, "FLAC", station.Codec)
	assert.Equal(t, 900, station.Kbps)
	assert.True(t, station.Variable, "the earlier report left it unknown, so this one fills it")
}

// TestFillCuts covers overlong reported details being cut to their limits in characters, and a
// failed write.
func TestFillCuts(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Long", grooveURL, Details{})
	require.NoError(t, err)

	long := grooveReport
	long.Genre, long.Description = strings.Repeat("é", maxName+5), strings.Repeat("ü", maxText+5)
	require.NoError(t, fill(ctx, db, grooveURL, long))

	station, err := Find(ctx, db, "Long")
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("é", maxName), station.Genre)
	assert.Equal(t, strings.Repeat("ü", maxText), station.Description)

	require.NoError(t, db.Close())
	require.Error(t, fill(ctx, db, grooveURL, grooveReport))
}

// TestRecorderRecord covers a station's details filled from what its stream said. It also covers
// a stream of another source left alone, and a failed fill being logged.
func TestRecorderRecord(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "Groove Salad", grooveURL, Details{})
	require.NoError(t, err)

	var logged bytes.Buffer

	log := zerolog.New(&logged)
	recorder := NewRecorder(db, &log)

	recorder.Record(ctx, &queue.Item{Source: "local", Ref: grooveURL}, grooveReport)

	station, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Empty(t, station.Codec, "a stream of another source fills no station")

	recorder.Record(ctx, &queue.Item{Source: source.RadioKey, Ref: grooveURL}, grooveReport)

	station, err = Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "MP3", station.Codec)

	require.NoError(t, db.Close())
	recorder.Record(ctx, &queue.Item{Source: source.RadioKey, Ref: grooveURL}, grooveReport)
	assert.Contains(t, logged.String(), "could not record what the station's stream reported")
}

// TestItem covers a station's queue item:
//   - played by the radio source from its stream URL.
//   - titled with its name.
//   - carrying the codec and bitrate known of its stream.
//   - with its logo as its cover's ref.
func TestItem(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/fip.aac", "AAC", "https://fip.example/fip.png", 192)

	assert.Equal(t, queue.Item{
		Source: source.RadioKey, Ref: "https://fip.example/fip.aac", Title: "FIP", Artist: "", Album: "",
		AlbumRef: "https://fip.example/fip.png", Genre: "", From: catalog.Origin{Source: "", Ref: ""},
		Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 192}, Gain: audio.Gain{},
		Year: 0, Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}, item)
}
