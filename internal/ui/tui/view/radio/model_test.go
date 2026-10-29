// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// failMsg is the message the test's call turns a failed controller call into.
type failMsg struct {
	// err is the failure.
	err error
}

// fakeLister serves stations from memory.
type fakeLister struct {
	// err fails every call when set.
	err error
	// stations are the stations it lists.
	stations []Station
}

// fakePlayer records the play and add commands it receives.
type fakePlayer struct {
	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]playback.Item
	// added records the items of each Add call.
	added [][]playback.Item
	// starts records the start of each Play call.
	starts []int
}

// clock is a clock the tests move by hand.
type clock struct {
	// at is the time the clock reads.
	at time.Time
}

// errRadio is the failure the fakes report.
var errRadio = errors.New("radio fake failed")

// The fake stands in for the controller.
var _ Controls = (*fakePlayer)(nil)

// list returns the stations, or err.
//
// Parameters:
//   - ctx: unused.
//
// Returns:
//   - []Station: the stations.
//   - error: err.
func (f *fakeLister) list(context.Context) ([]Station, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.stations, nil
}

// Play records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//   - start: the start, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakePlayer) Play(_ context.Context, items []playback.Item, start int) error {
	f.played = append(f.played, items)
	f.starts = append(f.starts, start)

	return f.err
}

// Add records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//
// Returns:
//   - error: err.
func (f *fakePlayer) Add(_ context.Context, items []playback.Item) error {
	f.added = append(f.added, items)

	return f.err
}

// now returns the time the clock reads.
//
// Returns:
//   - time.Time: the time.
func (c *clock) now() time.Time {
	return c.at
}

// boardStations returns the stations the Radio board lists, in its order, with what the board
// says decodes each.
//
// Returns:
//   - []Station: the stations.
func boardStations() []Station {
	stored := designtest.RadioStations()
	listed := make([]Station, 0, len(stored))

	for i := range stored {
		listed = append(listed, Listed(&stored[i], designtest.RadioDecoder(stored[i].Codec)))
	}

	return listed
}

// newWith returns a Radio view over lister and player that reads the time from now and logs to
// log, before it loads anything.
//
// Parameters:
//   - t: the test.
//   - lister: the stations it lists.
//   - player: the controller stand-in.
//   - now: the clock.
//   - log: where its failures go.
//
// Returns:
//   - *State: the view.
func newWith(t *testing.T, lister *fakeLister, player Controls, now func() time.Time, log *zerolog.Logger) *State {
	t.Helper()

	return New(Deps{
		Stations: lister.list, Ctrl: player,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg {
				if err := fn(t.Context()); err != nil {
					return failMsg{err: err}
				}

				return nil
			}
		},
		Run: designtest.Run(t), Now: now, Log: log,
	})
}

// newEmpty returns a Radio view that lists nothing, before it loads.
//
// Parameters:
//   - t: the test.
//   - now: the clock.
//
// Returns:
//   - *State: the view.
func newEmpty(t *testing.T, now func() time.Time) *State {
	t.Helper()

	log := zerolog.Nop()

	return newWith(t, &fakeLister{err: nil, stations: nil}, &fakePlayer{}, now, &log)
}

// loaded runs a load of the view and hands it what the load delivers.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the load.
func loaded(t *testing.T, s *State, cmd tea.Cmd) {
	t.Helper()

	require.NotNil(t, cmd)

	_, ok := s.Update(cmd())
	require.True(t, ok, "the load delivers the stations")
}

// radioWith returns a Radio view over player that has loaded the board's stations, with rows
// rows inside its panel.
//
// Parameters:
//   - t: the test.
//   - player: the controller stand-in.
//   - rows: the rows inside the panel.
//
// Returns:
//   - *State: the view.
func radioWith(t *testing.T, player Controls, rows int) *State {
	t.Helper()

	log := zerolog.Nop()
	s := newWith(t, &fakeLister{stations: boardStations(), err: nil}, player, time.Now, &log)

	s.Resize(rows)
	loaded(t, s, s.Load())

	return s
}

// boardView returns the Radio view the board shows: the stations loaded, NTS Radio 1 under the
// cursor, and the stream title on air for 0:42.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//
// Returns:
//   - *State: the view.
func boardView(t *testing.T, st *playback.State) *State {
	t.Helper()

	at := &clock{at: designtest.RadioEpoch()}
	log := zerolog.Nop()
	s := newWith(t, &fakeLister{stations: boardStations(), err: nil}, &fakePlayer{}, at.now, &log)

	s.Resize(designtest.RadioPanel().Height - style.BorderCells)
	loaded(t, s, s.Load())
	s.Observe(st)

	at.at = at.at.Add(designtest.RadioAge)
	s.Observe(st)

	for range designtest.RadioCursor {
		_, handled := s.Key("down")
		require.True(t, handled)
	}

	return s
}

// reportingPlayback returns the board's playback state with a stream that says what it plays.
//
// Returns:
//   - playback.State: the state.
func reportingPlayback() playback.State {
	st := designtest.RadioPlayback()
	st.Stream = media.Live{
		Name: "SomaFM: Groove Salad", Genre: "Ambient", Description: "Ambient beats & grooves",
		Format:   media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable: false, ICY: true,
	}

	return st
}

// TestListed covers a stored station becoming a row with its details and decoder, no favorite.
func TestListed(t *testing.T) {
	t.Parallel()

	added := designtest.RadioEpoch()
	row := Listed(&stations.Station{
		Added: added, Name: "FIP", URL: "https://fip.example/", Genre: "Jazz", Codec: "AAC", Country: "FR",
		Description: "Eclectic", Homepage: "", UUID: "", ID: 4, Kbps: 192, Variable: true,
	}, ffmpeg.SupportFFmpeg)

	assert.Equal(t, Station{
		Name: "FIP", URL: "https://fip.example/", Genre: "Jazz", Codec: "AAC", Country: "FR",
		Kbps: 192, Decoder: ffmpeg.SupportFFmpeg, ID: 4, Variable: true, Favorite: false,
	}, row)
}

// TestRadioOpen covers the first opening listing the stations and later ones listing nothing,
// and Reload listing them again only once they have loaded.
func TestRadioOpen(t *testing.T) {
	t.Parallel()

	s := newEmpty(t, time.Now)
	assert.Nil(t, s.Reload(), "a view that never listed its stations lists them when it opens")

	loaded(t, s, s.Open())
	assert.Nil(t, s.Open(), "the stations have loaded")

	loaded(t, s, s.Reload())
}

// TestRadioObserve covers the view noticing a radio station is current, which takes the NOW
// STREAMING block's rows from the list. It also covers dating title changes. A new title or a
// new entry restarts the age, and the same title keeps it.
func TestRadioObserve(t *testing.T) {
	t.Parallel()

	at := &clock{at: designtest.RadioEpoch()}
	start := at.at
	s := newEmpty(t, at.now)

	s.Resize(27)

	idle := playback.State{}
	s.Observe(&idle)
	assert.False(t, s.streaming)
	assert.Equal(t, 25, s.listRows(), "the list takes every row below its header")

	st := designtest.RadioPlayback()

	at.at = start.Add(time.Minute)
	s.Observe(&st)
	assert.True(t, s.streaming)
	assert.Equal(t, 20, s.listRows(), "the NOW STREAMING block and the gap above it take five rows")
	assert.Equal(t, start.Add(time.Minute), s.since, "a new title restarts the age")

	at.at = start.Add(2 * time.Minute)
	s.Observe(&st)
	assert.Equal(t, start.Add(time.Minute), s.since, "the same title keeps its age")
	assert.Equal(t, start.Add(2*time.Minute), s.seen)

	st.Queue[0].ID, st.Current = 8, 8

	at.at = start.Add(3 * time.Minute)
	s.Observe(&st)
	assert.Equal(t, start.Add(3*time.Minute), s.since, "the same title on another entry restarts the age")

	st.Queue[0].Item = playback.Item{
		Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Artist: "", Album: "", Year: 0, Duration: 0,
	}
	s.Observe(&st)
	assert.False(t, s.streaming, "a local track is not a station")

	s.Resize(1)
	assert.Zero(t, s.listRows(), "a panel too low for the header shows no rows")
}

// TestRadioObserveReloads covers the stations loading again when the current stream says
// something new about itself, so the details it filled in show. They do not load again when:
//   - the stream says nothing new.
//   - the stream says nothing at all.
//   - the view has not loaded the stations yet.
func TestRadioObserveReloads(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	unloaded := newWith(t, &fakeLister{stations: boardStations(), err: nil}, &fakePlayer{}, time.Now, &log)
	st := reportingPlayback()

	assert.Nil(t, unloaded.Observe(&st), "the stations load when the view opens")

	s := radioWith(t, &fakePlayer{}, 27)
	quiet := designtest.RadioPlayback()
	assert.Nil(t, s.Observe(&quiet), "a stream that says nothing fills nothing")

	cmd := s.Observe(&st)
	require.NotNil(t, cmd, "the stream's report fills the station's details")

	msg, ok := cmd().(stationsMsg)
	require.True(t, ok)
	assert.Equal(t, boardStations(), msg.stations)

	assert.Nil(t, s.Observe(&st), "the same report loads nothing")

	st.Stream.Description = "Chilled beats"
	assert.NotNil(t, s.Observe(&st), "a changed report loads the stations again")

	assert.Nil(t, s.Observe(&quiet), "a stream that stops saying anything fills nothing")
}

// TestRadioLoadFailureLogged covers a failure to list the stations reaching the log.
func TestRadioLoadFailureLogged(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := zerolog.New(&out)
	s := newWith(t, &fakeLister{stations: nil, err: errRadio}, &fakePlayer{}, time.Now, &log)

	loaded(t, s, s.Load())
	assert.Contains(t, out.String(), "could not list the radio stations")
}
