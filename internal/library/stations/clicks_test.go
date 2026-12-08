// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	settingsmocks "github.com/nicholas-fedor/gofi/internal/settings/mocks"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Fixtures of the click tests.
const (
	// fipURL is the stream of the station added from the directory.
	fipURL = "https://icecast.radiofrance.fr/fip-hifi.aac"
	// plainURL is the stream of the station added by its URL.
	plainURL = "https://radio.example/plain"
)

// errClick is the failure of a directory that cannot be reached.
var errClick = errors.New("no radio-browser server answered")

// playing returns a snapshot of a queue of a local track and two stations, with entry current
// in status.
//
// Parameters:
//   - current: the current entry: 1 for the track, 2 for FIP, 3 for the station added by URL.
//   - status: the transport status.
//
// Returns:
//   - playback.State: the snapshot.
func playing(current uint64, status playback.Status) playback.State {
	return playback.State{
		Queue: []queue.Entry{
			{ID: 1, Item: queue.Item{Source: "local", Ref: fipURL, Title: "Track"}},
			{ID: 2, Item: queue.Item{Source: source.RadioKey, Ref: fipURL, Title: "FIP"}},
			{ID: 3, Item: queue.Item{Source: source.RadioKey, Ref: plainURL, Title: "Plain"}},
		},
		Current: current, Status: status,
	}
}

// TestSendClicks covers a click for each start of a station added from the directory: a new
// entry heard while playing, and the same entry played again after a stop. These send nothing:
//   - pausing and resuming.
//   - a paused or stopped entry.
//   - a station that never opened.
//   - a local track with the same reference.
//   - a station added by its URL.
//
// A click that fails is logged and dropped.
func TestSendClicks(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "FIP", fipURL, Details{UUID: fipUUID})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "Plain", plainURL, Details{})
	require.NoError(t, err)

	// Every snapshot is queued before the clicks start, which takes a channel with room for them
	// all.
	states := make(chan playback.State, 16)
	opening := playing(2, playback.StatusPlaying)
	opening.Loading = true

	for _, state := range []playback.State{
		playing(2, playback.StatusPaused),
		opening,
		playing(2, playback.StatusStopped),
		playing(1, playback.StatusPlaying),
		playing(2, playback.StatusPlaying),
		playing(2, playback.StatusPaused),
		playing(2, playback.StatusPlaying),
		playing(3, playback.StatusPlaying),
		playing(2, playback.StatusPlaying),
		playing(2, playback.StatusStopped),
		playing(2, playback.StatusPlaying),
		playing(0, playback.StatusPlaying),
	} {
		states <- state
	}

	close(states)

	player := playbackmocks.NewMockSubscriber(t)
	player.EXPECT().Subscribe(mock.Anything).Return((<-chan playback.State)(states), nil).Once()

	clicker := mocks.NewMockClicker(t)
	clicker.EXPECT().Click(mock.Anything, fipUUID).Return(nil).Times(2)
	clicker.EXPECT().Click(mock.Anything, fipUUID).Return(errClick).Once()

	var logged bytes.Buffer

	log := zerolog.New(&logged).Level(zerolog.DebugLevel)

	SendClicks(ctx, db, player, clicker, nil, clicksOn(t), &log)

	assert.Contains(t, logged.String(), "could not tell radio-browser the station started")
	assert.Contains(t, logged.String(), errClick.Error())
}

// TestSendClicksWhileClicking covers a slow directory. A station stopped and played again while
// its first click still waits is a second start. That holds though the subscription keeps only
// the latest snapshot.
func TestSendClicksWhileClicking(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db := openStore(t)

		_, err := NewLibrary(db).AddStation(t.Context(), "FIP", fipURL, Details{UUID: fipUUID})
		require.NoError(t, err)

		// states holds the latest snapshot only, as the controller's subscriptions do.
		states := make(chan playback.State, 1)
		publish := func(state playback.State) {
			select {
			case <-states:
			default:
			}

			states <- state

			synctest.Wait()
		}

		player := playbackmocks.NewMockSubscriber(t)
		player.EXPECT().Subscribe(mock.Anything).Return((<-chan playback.State)(states), nil).Once()

		release := make(chan struct{})
		clicker := mocks.NewMockClicker(t)
		clicker.EXPECT().Click(mock.Anything, fipUUID).RunAndReturn(func(context.Context, string) error {
			<-release

			return nil
		}).Times(2)

		log := zerolog.Nop()
		cfg := clicksOn(t)
		done := make(chan struct{})

		go func() {
			SendClicks(t.Context(), db, player, clicker, nil, cfg, &log)
			close(done)
		}()

		publish(playing(2, playback.StatusPlaying))
		publish(playing(2, playback.StatusStopped))
		publish(playing(2, playback.StatusPlaying))

		close(release)
		close(states)
		<-done
	})
}

// TestSendClicksOff covers the radio.report_clicks setting turned off, and one that does not
// read. A station added from the directory and one played straight from it start. The directory
// hears of neither.
func TestSendClicksOff(t *testing.T) {
	t.Parallel()

	tests := map[string]func(cfg *settingsmocks.MockReader){
		"off": func(cfg *settingsmocks.MockReader) {
			cfg.EXPECT().Get(mock.Anything, settings.ReportClicksKey).Return(clicksSetting(t, false), nil)
		},
		"unreadable": func(cfg *settingsmocks.MockReader) {
			cfg.EXPECT().Get(mock.Anything, settings.ReportClicksKey).Return(settings.Value{}, errClick)
		},
	}

	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := openStore(t)
			ctx := t.Context()

			_, err := NewLibrary(db).AddStation(ctx, "FIP", fipURL, Details{UUID: fipUUID})
			require.NoError(t, err)

			picks := NewPicks()
			picks.Note(plainURL, "960e57c5-0601-11e8-ae97-52543be04c81")

			states := make(chan playback.State, 4)
			states <- playing(2, playback.StatusPlaying)
			states <- playing(3, playback.StatusPlaying)

			close(states)

			player := playbackmocks.NewMockSubscriber(t)
			player.EXPECT().Subscribe(mock.Anything).Return((<-chan playback.State)(states), nil).Once()

			cfg := settingsmocks.NewMockReader(t)
			setup(cfg)

			log := zerolog.Nop()

			// The clicker mock fails the test on any click.
			SendClicks(ctx, db, player, mocks.NewMockClicker(t), picks, cfg, &log)
		})
	}
}

// TestSendClicksStopped covers a player that has stopped sending nothing.
func TestSendClicksStopped(t *testing.T) {
	t.Parallel()

	player := playbackmocks.NewMockSubscriber(t)
	player.EXPECT().Subscribe(mock.Anything).Return(nil, errors.New("controller stopped")).Once()

	log := zerolog.Nop()

	SendClicks(t.Context(), openStore(t), player, mocks.NewMockClicker(t), nil, settingsmocks.NewMockReader(t), &log)
}

// clicksSetting returns the radio.report_clicks setting with a value.
//
// Parameters:
//   - t: the test.
//   - on: the value.
//
// Returns:
//   - settings.Value: the setting.
func clicksSetting(t *testing.T, on bool) settings.Value {
	t.Helper()

	def, err := settings.Builtin().Lookup(settings.ReportClicksKey)
	require.NoError(t, err)

	return settings.Value{Text: strconv.FormatBool(on), Def: def, Default: false}
}

// clicksOn returns settings whose radio.report_clicks reads as on, as it does by default.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settingsmocks.MockReader: the settings.
func clicksOn(t *testing.T) *settingsmocks.MockReader {
	t.Helper()

	cfg := settingsmocks.NewMockReader(t)
	cfg.EXPECT().Get(mock.Anything, settings.ReportClicksKey).Return(clicksSetting(t, true), nil)

	return cfg
}

// TestUUIDOf covers finding the directory's ID of a station by its stream. It also covers a
// stream no station from the directory has, and a closed database.
func TestUUIDOf(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "FIP by URL", fipURL, Details{})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "FIP", fipURL, Details{UUID: fipUUID})
	require.NoError(t, err)

	id, err := uuidOf(ctx, db, fipURL)
	require.NoError(t, err)
	assert.Equal(t, fipUUID, id)

	id, err = uuidOf(ctx, db, plainURL)
	require.NoError(t, err)
	assert.Empty(t, id)

	require.NoError(t, db.Close())

	_, err = uuidOf(ctx, db, fipURL)
	require.Error(t, err)

	state := playing(2, playback.StatusPlaying)
	require.Error(t, click(ctx, db, mocks.NewMockClicker(t), nil, clicksOn(t), &state),
		"a failed lookup sends no click")
}
