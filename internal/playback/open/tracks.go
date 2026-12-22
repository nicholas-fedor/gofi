// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"iter"
	"maps"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
)

// Tracks keeps the tracks the playback controller loaded, with the entry each one plays and the
// context its stream was opened under. It holds no lock, so only the controller's goroutine may use
// it.
type Tracks struct {
	// loaded maps each loaded track to the entry it plays.
	loaded map[*engine.Track]uint64
	// retired holds the tracks the engine finished with, which stay mapped while their buffered
	// tail can still be heard.
	retired map[*engine.Track]bool
	// cancels ends the context each loaded track's stream was opened under, once the track closes.
	cancels map[*engine.Track]context.CancelFunc
	// workers tracks the closes of retired tracks.
	workers *sync.WaitGroup
}

// NewTracks returns tracks that know no track yet.
//
// Parameters:
//   - workers: tracks the closes of retired tracks, which run off the controller's goroutine.
//
// Returns:
//   - *Tracks: the tracks.
func NewTracks(workers *sync.WaitGroup) *Tracks {
	return &Tracks{
		loaded:  make(map[*engine.Track]uint64),
		retired: make(map[*engine.Track]bool),
		cancels: make(map[*engine.Track]context.CancelFunc),
		workers: workers,
	}
}

// Add records a loaded track.
//
// Parameters:
//   - track: the track.
//   - id: the entry it plays.
//   - cancel: ends the context the track's stream was opened under, which bounds the stream for as
//     long as it plays, once the track closes.
func (t *Tracks) Add(track *engine.Track, id uint64, cancel context.CancelFunc) {
	t.loaded[track] = id
	t.cancels[track] = cancel
}

// All yields each loaded track with the entry it plays, retired tracks included.
//
// Returns:
//   - [iter.Seq2][*engine.Track, uint64]: the tracks and their entries.
func (t *Tracks) All() iter.Seq2[*engine.Track, uint64] {
	return maps.All(t.loaded)
}

// ID returns the entry track plays.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - uint64: the entry, or 0 for a track it does not know.
func (t *Tracks) ID(track *engine.Track) uint64 {
	return t.loaded[track]
}

// Prune forgets the retired tracks other than heard, whose buffered tails nobody hears any more.
//
// Parameters:
//   - heard: the track the device plays now, or nil.
//   - forget: called with each track forgotten, so what else is kept of it goes too.
func (t *Tracks) Prune(heard *engine.Track, forget func(*engine.Track)) {
	for track := range t.retired {
		if track != heard {
			delete(t.retired, track)
			delete(t.loaded, track)
			forget(track)
		}
	}
}

// Retire closes a track the engine finished with on a worker.
//
// Closing waits on an ffmpeg process or a live stream's decoder, so it runs off the controller's
// goroutine. The context the track's stream was opened under ends once the decoder has closed.
// Retire leaves the track mapped to its entry until [Tracks.Prune] forgets it, since its buffered
// tail can still be heard.
//
// Parameters:
//   - track: the finished track.
func (t *Tracks) Retire(track *engine.Track) {
	cancel, ok := t.cancels[track]
	if ok {
		delete(t.cancels, track)
	}

	t.workers.Go(func() {
		// Close errors on a finished decoder leave nothing to recover.
		_ = track.Close()

		if cancel != nil {
			cancel()
		}
	})

	t.retired[track] = true
}
