// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// albumItem returns a queue item on an album with a track gain and an album gain in dB.
//
// Parameters:
//   - ref: the item's ref.
//   - album: the album's ref, or "" for none.
//   - track: the track gain.
//   - albumGain: the album gain.
//
// Returns:
//   - queue.Item: the item.
func albumItem(ref, album string, track, albumGain float64) queue.Item {
	return queue.Item{
		Source: "test", Ref: ref, Title: ref, AlbumRef: album,
		Gain: audio.Gain{TrackGain: track, AlbumGain: albumGain, TrackGainKnown: true, AlbumGainKnown: true},
	}
}

// TestTracksFor covers the gain an entry plays at. Auto mode plays album gain while an entry of the
// same album plays beside it, and track gain otherwise. An entry that is not queued plays at the
// fallback gain.
func TestTracksFor(t *testing.T) {
	t.Parallel()

	queued := queue.New(rand.New(rand.NewPCG(1, 2)))
	ids := queued.Add([]queue.Item{
		albumItem("x1", "X", -7, -6), albumItem("x2", "X", -5, -6), albumItem("y1", "Y", -3, -2),
	})

	gains := NewTracks(Settings{Mode: ModeAuto, Preamp: 0, Fallback: -9, Clip: false})

	assert.Equal(t, Applied{DB: -6, Peak: 0, Source: SourceAlbum, Limited: false}, gains.For(queued, ids[0]))
	assert.Equal(t, Applied{DB: -3, Peak: 0, Source: SourceTrack, Limited: false}, gains.For(queued, ids[2]))
	assert.Equal(t, Applied{DB: -9, Peak: 0, Source: SourceFallback, Limited: false}, gains.For(queued, 99),
		"an entry that is not queued plays at the fallback gain")

	gains.Set(Settings{Mode: ModeOff, Preamp: math.NaN(), Fallback: 0, Clip: false})
	assert.Equal(t, Applied{}, gains.For(queued, ids[0]), "no gain plays with ReplayGain off")
}

// TestTracksKeep covers the gain kept for a track, which reads back until the track is forgotten,
// and a track the gains do not know, which plays at no gain.
func TestTracksKeep(t *testing.T) {
	t.Parallel()

	gains := NewTracks(Settings{Mode: ModeTrack, Preamp: 0, Fallback: 0, Clip: false})
	track := engine.NewTrack(nil, 1)
	gain := Applied{DB: -4, Peak: 0, Source: SourceTrack, Limited: false}

	assert.Equal(t, Applied{}, gains.Of(track), "an unknown track plays at no gain")

	gains.Keep(track, gain)
	assert.Equal(t, gain, gains.Of(track))

	gains.Forget(track)
	assert.Equal(t, Applied{}, gains.Of(track), "a forgotten track plays at no gain")
}
