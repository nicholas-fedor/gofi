// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// streamKeys returns the keys of the streams whose details or what is on air are kept, sorted.
//
// Parameters:
//   - s: the streams.
//
// Returns:
//   - []string: the keys.
func streamKeys(s *Streams) []string {
	keys := slices.Collect(maps.Keys(s.details))
	for key := range s.onAir {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	slices.Sort(keys)

	return keys
}

// TestLivePrunes covers dropping the details and what is on air of the streams whose entries are
// not in the queue.
//
// This bounds what a long session of stations keeps to the streams in its queue. It also covers an
// item that is not a live stream showing none.
func TestLivePrunes(t *testing.T) {
	t.Parallel()

	queued := queue.New(rand.New(rand.NewPCG(1, 2)))
	ids := queued.Add([]queue.Item{
		{Source: "test", Ref: "station", Title: "station"},
		{Source: "test", Ref: "song", Title: "song"},
		{Source: "test", Ref: "other", Title: "other"},
	})

	station, _ := queued.Entry(ids[0])
	song, _ := queued.Entry(ids[1])
	other, _ := queued.Entry(ids[2])

	streams := NewStreams()
	streams.Record(&station.Item, audio.Live{Name: "SomaFM: Groove Salad"}, queued)
	streams.Record(&other.Item, audio.Live{Name: "Radio Paradise"}, queued)

	onAir, live := streams.Of(&song.Item)
	assert.Equal(t, audio.OnAir{}, onAir)
	assert.Equal(t, audio.Live{}, live, "an item that is not a live stream shows none")

	require.True(t, queued.Remove(ids[0]))

	feed := &audio.LiveFeed{}
	feed.Set(audio.OnAir{Title: "Air - Alone in Kyoto", Art: "https://x.example/talkie-walkie.jpg"})

	track := engine.NewTrack(&decode.Decoded{Live: feed}, 1)
	tracks := maps.All(map[*engine.Track]uint64{track: ids[2]})

	assert.True(t, streams.Take(tracks, queued), "what is on air came")
	assert.Equal(t, []string{other.Item.StreamKey()}, streamKeys(streams), "a removed entry's stream is dropped")

	onAir, live = streams.Of(&other.Item)
	assert.Equal(t, audio.OnAir{Title: "Air - Alone in Kyoto", Art: "https://x.example/talkie-walkie.jpg"}, onAir)
	assert.Equal(t, "Radio Paradise", live.Name)

	assert.False(t, streams.Take(tracks, queued), "what is on air is taken once")
}
