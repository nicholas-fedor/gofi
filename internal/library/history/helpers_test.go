// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fakeController hands the follower the snapshots a test shows, as the controller's
// subscription would.
type fakeController struct {
	// states is the subscription.
	states chan playback.State
	// err is what Subscribe returns, or nil.
	err error
}

// memory keeps the plays the follower records in memory, so the rule's tests need no database in
// their bubble.
type memory struct {
	// err is what Record returns, or nil.
	err error
	// plays are the plays recorded.
	plays []Heard
	// mu guards plays.
	mu sync.Mutex
}

// player shows snapshots of a queue to a follower in a synctest bubble, 250 ms apart as the
// controller publishes them. It reads back the plays the follower records.
type player struct {
	// ctrl is the fake controller the follower reads.
	ctrl *fakeController
	// rec receives the follower's plays.
	rec *memory
	// st is the snapshot shown next.
	st playback.State
}

// tick is the time between two snapshots of a playing entry, as the controller refreshes it.
const tick = 250 * time.Millisecond

// errRecord is a write that fails.
var errRecord = errors.New("disk full")

// Subscribe returns the subscription, or the fake's failure.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - <-chan playback.State: the subscription.
//   - error: the fake's failure, or nil.
func (f *fakeController) Subscribe(context.Context) (<-chan playback.State, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.states, nil
}

// Record keeps a play in memory, or fails as the fake says.
//
// Parameters:
//   - _: unused.
//   - heard: the play.
//
// Returns:
//   - error: the fake's failure, or nil.
func (m *memory) Record(_ context.Context, heard *Heard) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.plays = append(m.plays, *heard)

	return m.err
}

// newPlayer starts a follower of a queue in the test's bubble, which ends when the test does.
//
// Parameters:
//   - t: the test, in a synctest bubble.
//   - queued: the queue.
//
// Returns:
//   - *player: the player, with nothing current.
func newPlayer(t *testing.T, queued ...queue.Entry) *player {
	t.Helper()

	p := &player{
		ctrl: &fakeController{states: make(chan playback.State), err: nil},
		rec:  &memory{err: nil, plays: nil, mu: sync.Mutex{}},
		st:   playback.State{Queue: queued, Volume: 1},
	}

	log := zerolog.Nop()
	done := make(chan struct{})

	go func() {
		Follow(t.Context(), p.ctrl, p.rec, &log)
		close(done)
	}()

	t.Cleanup(func() {
		close(p.ctrl.states)
		<-done
	})

	return p
}

// entry returns a queue entry of a local track.
//
// Parameters:
//   - id: the entry ID.
//   - title: the track's title.
//   - length: the track's length, or 0 when unknown.
//
// Returns:
//   - queue.Entry: the entry.
func entry(id uint64, title string, length time.Duration) queue.Entry {
	return queue.Entry{ID: id, Item: queue.Item{
		Source: "local", Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		ArtistRef: "Massive Attack", Album: "Mezzanine", Duration: length,
	}}
}

// plays returns the titles of the plays recorded so far, each with the stream title it counted
// with, if any.
//
// Returns:
//   - []string: such as Angel, or Groove Salad: Air - Alone in Kyoto.
func (p *player) plays() []string {
	p.rec.mu.Lock()
	defer p.rec.mu.Unlock()

	names := make([]string, 0, len(p.rec.plays))

	for i := range p.rec.plays {
		name := p.rec.plays[i].Item.Title
		if p.rec.plays[i].StreamTitle != "" {
			name += ": " + p.rec.plays[i].StreamTitle
		}

		names = append(names, name)
	}

	return names
}

// heard returns the plays recorded so far.
//
// Returns:
//   - []Heard: the plays.
func (p *player) heard() []Heard {
	p.rec.mu.Lock()
	defer p.rec.mu.Unlock()

	return append([]Heard(nil), p.rec.plays...)
}

// show sends the snapshot and waits for the follower to take it in.
func (p *player) show() {
	p.st.Version++
	p.ctrl.states <- p.st

	synctest.Wait()
}

// open makes an entry current and loading, as playing it does. After wait, it opens the entry at
// position at, playing.
//
// Parameters:
//   - id: the entry ID.
//   - wait: how long the entry takes to open, with a snapshot every 250 ms.
//   - at: where the entry opens.
func (p *player) open(id uint64, wait, at time.Duration) {
	p.st.Current, p.st.Position, p.st.Status, p.st.Loading, p.st.Duration = id, 0, playback.StatusPlaying, true, 0
	p.show()

	for range wait / tick {
		time.Sleep(tick)
		p.show()
	}

	p.st.Loading, p.st.Position = false, at
	p.show()
}

// play plays for d, with a snapshot every 250 ms.
//
// Parameters:
//   - d: how long to play.
func (p *player) play(d time.Duration) {
	if p.st.Status != playback.StatusPlaying {
		p.st.Status = playback.StatusPlaying
		p.show()
	}

	for range d / tick {
		time.Sleep(tick)
		p.st.Position += tick
		p.show()
	}
}

// seek moves the position at once.
//
// Parameters:
//   - to: the new position.
func (p *player) seek(to time.Duration) {
	time.Sleep(10 * time.Millisecond)
	p.st.Position = to
	p.show()
}

// newStore opens a fresh database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func newStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}
