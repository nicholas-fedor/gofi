// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
)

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
