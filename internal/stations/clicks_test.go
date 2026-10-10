// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"bytes"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/stations/mocks"
)

// Fixtures of the click tests.
const (
	// fipURL is the stream of the station added from the directory.
	fipURL = "https://icecast.radiofrance.fr/fip-hifi.aac"
	// plainURL is the stream of the station added by its URL.
	plainURL = "https://radio.example/plain"
)

// errClick stands in for a directory that cannot be reached.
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
		Queue: []playback.Entry{
			{ID: 1, Item: playback.Item{Source: "local", Ref: fipURL, Title: "Track"}},
			{ID: 2, Item: playback.Item{Source: radio.Name, Ref: fipURL, Title: "FIP"}},
			{ID: 3, Item: playback.Item{Source: radio.Name, Ref: plainURL, Title: "Plain"}},
		},
		Current: current, Status: status,
	}
}

// TestSendClicks covers a click for each start of a station added from the directory: a new
// entry heard while playing, and the same entry played again after a stop. Pausing and resuming,
// a paused or stopped entry, a station that never opened, a local track with the same
// reference, and a station added by its URL send nothing, and a click that fails is logged and
// dropped.
func TestSendClicks(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := AddDetailed(ctx, db, "FIP", fipURL, Details{UUID: fipUUID})
	require.NoError(t, err)

	_, err = Add(ctx, db, "Plain", plainURL)
	require.NoError(t, err)

	// Every snapshot is queued before the clicks start, so the channel holds them all.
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

	player := mocks.NewMockSubscriber(t)
	player.EXPECT().Subscribe(mock.Anything).Return((<-chan playback.State)(states), nil).Once()

	clicker := mocks.NewMockClicker(t)
	clicker.EXPECT().Click(mock.Anything, fipUUID).Return(nil).Times(2)
	clicker.EXPECT().Click(mock.Anything, fipUUID).Return(errClick).Once()

	var logged bytes.Buffer

	log := zerolog.New(&logged).Level(zerolog.DebugLevel)

	SendClicks(ctx, db, player, clicker, nil, &log)

	assert.Contains(t, logged.String(), "could not tell radio-browser the station started")
	assert.Contains(t, logged.String(), errClick.Error())
}

// TestSendClicksStopped covers a player that has stopped sending nothing.
func TestSendClicksStopped(t *testing.T) {
	t.Parallel()

	player := mocks.NewMockSubscriber(t)
	player.EXPECT().Subscribe(mock.Anything).Return(nil, errors.New("controller stopped")).Once()

	log := zerolog.Nop()

	SendClicks(t.Context(), openStore(t), player, mocks.NewMockClicker(t), nil, &log)
}

// TestUUIDOf covers finding the directory's ID of a station by its stream, a stream no station
// from the directory has, and a closed database.
func TestUUIDOf(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := Add(ctx, db, "FIP by URL", fipURL)
	require.NoError(t, err)

	_, err = AddDetailed(ctx, db, "FIP", fipURL, Details{UUID: fipUUID})
	require.NoError(t, err)

	id, err := UUIDOf(ctx, db, fipURL)
	require.NoError(t, err)
	assert.Equal(t, fipUUID, id)

	id, err = UUIDOf(ctx, db, plainURL)
	require.NoError(t, err)
	assert.Empty(t, id)

	require.NoError(t, db.Close())

	_, err = UUIDOf(ctx, db, fipURL)
	require.Error(t, err)

	state := playing(2, playback.StatusPlaying)
	require.Error(t, click(ctx, db, mocks.NewMockClicker(t), nil, &state), "a failed lookup sends no click")
}
