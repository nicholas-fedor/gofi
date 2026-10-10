// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// player feeds snapshots of a queue to a watch in a synctest bubble, as the controller would,
// and reads back the events.
type player struct {
	// states is the subscription the watch reads.
	states chan playback.State
	// box receives the watch's events.
	box *mailbox
	// st is the snapshot shown next.
	st playback.State
}

// second is the time between two snapshots of a playing track.
const second = time.Second

// newPlayer starts a watch of a queue in the test's bubble, stopped when the test ends.
//
// Parameters:
//   - t: the test, in a synctest bubble.
//   - queue: the queue.
//
// Returns:
//   - *player: the player, with nothing current.
func newPlayer(t *testing.T, queue ...playback.Entry) *player {
	t.Helper()

	p := &player{states: make(chan playback.State), box: newMailbox(), st: playback.State{Queue: queue, Volume: 1}}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		watch(ctx, p.states, p.box)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return p
}

// events returns what happened since the last call, as each event's kind and track title.
//
// Returns:
//   - []string: the events, such as counted Angel.
func (p *player) events() []string {
	taken, _ := p.box.take()

	names := make([]string, 0, len(taken))
	for _, ev := range taken {
		names = append(names, map[eventKind]string{
			eventStarted: "started", eventCounted: "counted", eventStopped: "stopped",
		}[ev.kind]+" "+ev.track.Title)
	}

	return names
}

// pause pauses, and keeps showing the paused track for d.
//
// Parameters:
//   - d: how long the track stays paused.
func (p *player) pause(d time.Duration) {
	p.st.Status = playback.StatusPaused
	p.show()

	for range d / second {
		time.Sleep(second)
		p.show()
	}
}

// play plays for d, with a snapshot after each tick. A track that was not playing shows as
// playing at once, as the controller publishes a snapshot when it resumes.
//
// Parameters:
//   - d: how long to play.
//   - tick: the time between snapshots.
func (p *player) play(d, tick time.Duration) {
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

// show sends the snapshot and waits for the watch to take it in.
func (p *player) show() {
	p.st.Version++
	p.states <- p.st

	synctest.Wait()
}

// start makes an entry current at its start, in status, as playing it or going to it does.
//
// Parameters:
//   - id: the entry ID.
//   - status: the transport status.
func (p *player) start(id uint64, status playback.Status) {
	p.st.Current, p.st.Position, p.st.Status, p.st.Duration = id, 0, status, 0
	p.show()
}

// TestCountHalf covers a track of six minutes, which counts once half of it played and not a
// second before, and is reported as playing when it starts.
func TestCountHalf(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute+19*time.Second))

		p.start(1, playback.StatusPlaying)
		assert.Equal(t, []string{"started Angel"}, p.events())

		p.play(189*second, second)
		assert.Empty(t, p.events(), "189 s is under half of 6:19")

		p.play(second, second)
		assert.Equal(t, []string{"counted Angel"}, p.events())

		p.play(time.Minute, second)
		assert.Empty(t, p.events(), "a play counts once")
	})
}

// TestCountRules covers when a play counts, by its track's length: the 30 s minimum, the
// 4-minute cap, a length unknown until the decoder gives it, a length never known, and a
// track under 30 s, which never counts. Snapshots five seconds apart, as a slow reader sees
// them, count the same.
func TestCountRules(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		// length is the item's length.
		length time.Duration
		// decoded is the length the decoder gives, or 0.
		decoded time.Duration
		// counts is when the play counts, or 0 for never.
		counts time.Duration
		// tick is the time between snapshots.
		tick time.Duration
	}{
		{name: "minimum", length: 40 * second, decoded: 0, counts: 30 * second, tick: second},
		{name: "cap", length: 20 * time.Minute, decoded: 0, counts: 4 * time.Minute, tick: second},
		{name: "decoder", length: 0, decoded: 2 * time.Minute, counts: time.Minute, tick: second},
		{name: "unknown", length: 0, decoded: 0, counts: 4 * time.Minute, tick: second},
		{name: "short", length: 29 * second, decoded: 0, counts: 0, tick: second},
		{name: "slow reader", length: 5 * time.Minute, decoded: 0, counts: 150 * second, tick: 5 * second},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				p := newPlayer(t, entry(1, "Track", tc.length))

				p.start(1, playback.StatusPlaying)
				p.st.Duration = tc.decoded
				assert.Equal(t, []string{"started Track"}, p.events())

				if tc.counts == 0 {
					p.play(tc.length, tc.tick)
					assert.Empty(t, p.events(), "a track under 30 s never counts")

					return
				}

				p.play(tc.counts-tc.tick, tc.tick)
				assert.Empty(t, p.events())

				p.play(tc.tick, tc.tick)
				assert.Equal(t, []string{"counted Track"}, p.events())
			})
		})
	}
}

// TestCountPause covers a pause: the time paused adds nothing, and the play counts once it has
// played long enough on either side of the pause.
func TestCountPause(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute))

		p.start(1, playback.StatusPlaying)
		p.play(time.Minute, second)
		p.pause(10 * time.Minute)
		assert.Equal(t, []string{"started Angel"}, p.events(), "a pause neither stops nor counts")

		p.play(2*time.Minute-second, second)
		assert.Empty(t, p.events(), "2:59 played of 3:00")

		p.play(second, second)
		assert.Equal(t, []string{"counted Angel"}, p.events())
	})
}

// TestCountSeek covers seeks: a jump forward adds no played time, nor does a jump back, which
// before the play counts goes on with the same play.
func TestCountSeek(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute))

		p.start(1, playback.StatusPlaying)
		p.play(10*second, second)
		p.seek(5 * time.Minute)
		p.play(10*second, second)
		p.seek(0)
		assert.Equal(t, []string{"started Angel"}, p.events(), "a jump back before counting goes on")

		p.play(160*second-second, second)
		assert.Empty(t, p.events(), "the seeks added nothing: 179 s played")

		p.play(second, second)
		assert.Equal(t, []string{"counted Angel"}, p.events())
	})
}

// TestCountTrackChange covers moving to another entry: the play of the first ends without
// counting, and the play of the next starts with nothing played.
func TestCountTrackChange(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute), entry(2, "Teardrop", time.Minute))

		p.start(1, playback.StatusPlaying)
		p.play(2*time.Minute, second)
		p.start(2, playback.StatusPlaying)
		assert.Equal(t, []string{"started Angel", "stopped Angel", "started Teardrop"}, p.events())

		p.play(29*second, second)
		assert.Empty(t, p.events(), "the time Angel played does not carry over")

		p.play(second, second)
		assert.Equal(t, []string{"counted Teardrop"}, p.events())

		p.st.Current = 0
		p.show()
		assert.Equal(t, []string{"stopped Teardrop"}, p.events(), "nothing current ends the play")
	})
}

// TestCountRestart covers a track that starts over after it counted, as repeat one does: a new
// play begins, and counts again. A paused entry starts its play only once it plays.
func TestCountRestart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Teardrop", time.Minute))

		p.start(1, playback.StatusPaused)
		assert.Empty(t, p.events(), "a restored, paused entry has not started")

		p.play(time.Minute, second)
		assert.Equal(t, []string{"started Teardrop", "counted Teardrop"}, p.events())

		p.seek(0)
		p.play(30*second, second)
		assert.Equal(t, []string{"stopped Teardrop", "started Teardrop", "counted Teardrop"}, p.events())
	})
}

// TestCountStop covers a stop: the play's stretch ends, and playing again reports a start of
// the same play, which counts by the time played before and after.
func TestCountStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Teardrop", 2*time.Minute))

		p.start(1, playback.StatusPlaying)
		p.play(40*second, second)
		p.st.Status, p.st.Position = playback.StatusStopped, 0
		p.show()
		assert.Equal(t, []string{"started Teardrop", "stopped Teardrop"}, p.events())

		p.play(20*second, second)
		assert.Equal(t, []string{"started Teardrop", "counted Teardrop"}, p.events())
	})
}

// TestCountPodcast covers a podcast episode, which is no music play: it is not reported, however
// long it plays, and the track after it counts as usual.
func TestCountPodcast(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		episode := entry(1, "Bonobo - Kerala", 20*time.Minute)
		episode.Item.Source, episode.Item.Ref = "podcast", "17"

		p := newPlayer(t, episode, entry(2, "Angel", time.Minute))

		p.start(1, playback.StatusPlaying)
		p.play(15*time.Minute, 10*second)
		assert.Empty(t, p.events(), "an episode is never reported")

		p.start(2, playback.StatusPlaying)
		p.play(time.Minute, second)
		assert.Equal(t, []string{"started Angel", "counted Angel"}, p.events())
	})
}

// TestCountRadio covers a live stream: each title of the form Artist - Title is a play, which
// counts when the station replaces it after 30 s of it were heard, or after 4 minutes, but not
// when the listener leaves it early or late. A title without an artist is no play.
func TestCountRadio(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, station(1), entry(2, "Angel", 6*time.Minute))

		p.st.StreamTitle = "Station ID"
		p.start(1, playback.StatusPlaying)
		p.play(time.Minute, second)
		assert.Empty(t, p.events(), "a title without an artist is no play")

		p.st.StreamTitle = "Boards of Canada - Roygbiv"
		p.show()
		p.play(29*second, second)
		p.st.StreamTitle = "Bonobo - Kiara"
		p.show()
		assert.Equal(t, []string{"started Roygbiv", "stopped Roygbiv", "started Kiara"}, p.events(),
			"29 s heard is not enough")

		p.play(30*second, second)
		p.st.StreamTitle = "Air - La Femme d'Argent"
		p.show()
		assert.Equal(t, []string{"counted Kiara", "stopped Kiara", "started La Femme d'Argent"}, p.events())

		p.play(4*time.Minute, second)
		assert.Equal(t, []string{"counted La Femme d'Argent"}, p.events(), "4 minutes count on their own")

		p.st.StreamTitle = "Moby - Porcelain"
		p.show()
		p.play(time.Minute, second)
		p.start(2, playback.StatusPlaying)
		assert.Equal(t, []string{
			"stopped La Femme d'Argent", "started Porcelain", "stopped Porcelain", "started Angel",
		}, p.events(), "leaving the station does not count its title")
	})
}
