// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Tracks keeps the ReplayGain settings and the gain each loaded track plays at. It holds no
// lock, so only the playback controller's goroutine may use it.
type Tracks struct {
	// applied is the gain each loaded track plays at, with the settings it follows.
	applied map[*engine.Track]trackGain
	// settings configure ReplayGain.
	settings Settings
}

// trackGain is the gain a loaded track plays at, and the settings it was worked out under.
type trackGain struct {
	// gain is the gain the track plays at.
	gain Applied
	// settings are the ReplayGain settings the gain was worked out under.
	settings Settings
}

// NewTracks returns gains that know no track yet, under settings.
//
// Parameters:
//   - settings: the settings. A preamp or fallback that is not finite counts as 0 dB.
//
// Returns:
//   - *Tracks: the gains.
func NewTracks(settings Settings) *Tracks {
	return &Tracks{applied: make(map[*engine.Track]trackGain), settings: settings.sanitized()}
}

// For works out the gain that a queue entry plays at under the current settings and queue. In
// auto mode, album gain plays while an entry of the same album plays beside it, and track gain
// otherwise.
//
// Parameters:
//   - queued: the queue.
//   - id: the entry.
//
// Returns:
//   - Applied: the gain, or the fallback gain for an entry that is not queued.
func (t *Tracks) For(queued *queue.Queue, id uint64) Applied {
	entry, _ := queued.Entry(id)

	prefer := t.settings.Mode
	if prefer == ModeAuto {
		prefer = ModeTrack

		if queued.BesideAlbum(id) {
			prefer = ModeAlbum
		}
	}

	return t.settings.applied(&entry.Item.Gain, prefer)
}

// Forget drops what is kept of track, once nobody hears it any more.
//
// Parameters:
//   - track: the track.
func (t *Tracks) Forget(track *engine.Track) {
	delete(t.applied, track)
}

// Keep records the gain track plays at, under the settings now.
//
// Parameters:
//   - track: the track.
//   - gain: the gain it plays at.
func (t *Tracks) Keep(track *engine.Track, gain Applied) {
	t.applied[track] = trackGain{gain: gain, settings: t.settings}
}

// Of returns the gain track plays at.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - Applied: the gain, or no gain for a track it does not know.
func (t *Tracks) Of(track *engine.Track) Applied {
	return t.applied[track].gain
}

// Set changes the settings. The tracks take them on at the next [Tracks.Sync].
//
// Parameters:
//   - settings: the new settings. A preamp or fallback that is not finite counts as 0 dB.
func (t *Tracks) Set(settings Settings) {
	t.settings = settings.sanitized()
}

// Sync brings the gain of the tracks the engine decodes in line with the settings and the queue,
// which the last command or track change may have changed. The track being decoded keeps its
// level from start to end through queue edits, such as a shuffle that leaves it without its album
// beside it in auto mode. Only a change of the settings moves it, over the engine's ramp. The
// track queued next is not heard yet, so it follows the queue as well. A track whose entry has
// left the queue keeps its gain.
//
// Parameters:
//   - eng: the engine, whose tracks' gains change.
//   - queued: the queue.
//   - idOf: returns the entry a track plays.
func (t *Tracks) Sync(eng *engine.Engine, queued *queue.Queue, idOf func(*engine.Track) uint64) {
	cur, next := eng.Tracks()

	for _, track := range []*engine.Track{cur, next} {
		if track == nil {
			continue
		}

		have := t.applied[track]
		if track == cur && have.settings == t.settings {
			continue
		}

		id := idOf(track)
		if _, ok := queued.Entry(id); !ok {
			continue
		}

		want := t.For(queued, id)

		t.applied[track] = trackGain{gain: want, settings: t.settings}

		if want != have.gain {
			eng.SetGain(track, want.Multiplier())
		}
	}
}
