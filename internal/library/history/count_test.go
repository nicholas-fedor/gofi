// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestCountThirtySeconds covers a long track, which does not count heard for 29 seconds, and counts
// once heard for 30. The play keeps when it was first heard and how long. The seconds it took to
// open do not count.
func TestCountThirtySeconds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute))

		p.open(1, 5*time.Second, 0)
		opened := time.Now()

		p.play(29 * time.Second)
		assert.Empty(t, p.plays(), "29 s heard does not count")

		p.play(time.Second)
		assert.Equal(t, []string{"Angel"}, p.plays())

		p.play(time.Minute)
		assert.Equal(t, []string{"Angel"}, p.plays(), "a play counts once")

		heard := p.heard()
		require.Len(t, heard, 1)
		assert.Equal(t, opened, heard[0].Started, "the play starts when it is first heard")
		assert.Equal(t, 30*time.Second, heard[0].Heard)
	})
}

// TestCountShortTrack covers a track under 30 seconds, which does not count with two seconds to go
// and does once its last tick is heard. It also counts when the next entry takes its place before
// its last snapshots arrive.
func TestCountShortTrack(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Intro", 20*time.Second), entry(2, "Outro", 20*time.Second),
			entry(3, "Angel", 6*time.Minute))

		p.open(1, 0, 0)
		p.play(18 * time.Second)
		assert.Empty(t, p.plays(), "a short track counts at its end")

		p.play(1750 * time.Millisecond)
		assert.Equal(t, []string{"Intro"}, p.plays(), "heard to its last tick")

		p.open(2, 0, 0)
		p.play(18500 * time.Millisecond)
		assert.Equal(t, []string{"Intro"}, p.plays())

		// The rest of "Outro" plays with no snapshot, and "Angel" follows it.
		time.Sleep(1500 * time.Millisecond)
		p.open(3, 0, 0)
		assert.Equal(t, []string{"Intro", "Outro"}, p.plays(), "heard to its end before Angel")
	})
}

// TestCountSeek covers seeks, which add nothing heard and never count a play twice. A seek forward
// skips what it passes, and a seek back, even to the start, plays on in the same play.
func TestCountSeek(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", 6*time.Minute))

		p.open(1, 0, 0)
		p.play(10 * time.Second)
		p.seek(3 * time.Minute)
		p.play(10 * time.Second)
		assert.Empty(t, p.plays(), "the seek forward adds nothing heard")

		p.play(10 * time.Second)
		assert.Equal(t, []string{"Angel"}, p.plays())

		p.seek(10 * time.Second)
		p.play(40 * time.Second)
		p.seek(0)
		p.play(40 * time.Second)
		assert.Equal(t, []string{"Angel"}, p.plays(), "a seek does not count twice")
	})
}

// TestCountLoading covers an entry that is loading. The time it loads never counts, which here is
// two minutes. Nor does the jump to where it opens count, such as an episode resuming.
func TestCountLoading(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		episode := queue.Entry{ID: 1, Item: queue.Item{
			Source: "podcast", Ref: "7", Title: "Bonus", Artist: "Gofi Radio", Album: "Members Only",
			Duration: time.Hour,
		}}
		p := newPlayer(t, episode)

		p.st.Current, p.st.Status, p.st.Loading = 1, playback.StatusPlaying, true
		p.show()

		for range 2 * time.Minute / tick {
			time.Sleep(tick)
			p.st.Position += tick
			p.show()
		}

		assert.Empty(t, p.plays(), "nothing counts while the entry loads")

		p.st.Loading, p.st.Position = false, 20*time.Minute
		p.show()
		p.play(29 * time.Second)
		assert.Empty(t, p.plays(), "the jump to where the episode resumes adds nothing")

		p.play(time.Second)
		assert.Equal(t, []string{"Bonus"}, p.plays(), "a podcast episode counts")
	})
}

// TestCountStation covers a station, which counts once per start after 30 seconds. The play keeps
// the stream title on air then, whichever titles come before and after it.
func TestCountStation(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		station := queue.Entry{ID: 1, Item: queue.Item{
			Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "Groove Salad",
		}}
		p := newPlayer(t, station)

		p.open(1, time.Second, 0)
		p.st.StreamTitle = "Boards of Canada - Roygbiv"
		p.play(20 * time.Second)

		p.st.StreamTitle = "Air - Alone in Kyoto"
		p.play(10 * time.Second)
		assert.Equal(t, []string{"Groove Salad: Air - Alone in Kyoto"}, p.plays())

		p.st.StreamTitle = "Bonobo - Kong"
		p.play(5 * time.Minute)
		assert.Len(t, p.plays(), 1, "a station counts once per start")
	})
}

// TestCountStarts covers what starts a new play of the same entry. Repeat one playing it again from
// its end does, and so does playing again after a stop. A pause starts none and adds nothing heard.
func TestCountStarts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Teardrop", 40*time.Second))

		p.open(1, 0, 0)
		p.play(39750 * time.Millisecond)
		assert.Equal(t, []string{"Teardrop"}, p.plays())

		// Repeat one plays it again from its start.
		time.Sleep(tick)
		p.st.Position = 0
		p.show()
		p.play(30 * time.Second)
		assert.Equal(t, []string{"Teardrop", "Teardrop"}, p.plays(), "repeat one starts a new play")

		p.st.Status = playback.StatusPaused
		p.show()
		time.Sleep(time.Minute)
		p.show()

		p.st.Status, p.st.Position = playback.StatusStopped, 0
		p.show()
		p.play(29 * time.Second)
		assert.Len(t, p.plays(), 2, "neither the pause nor the stop counts")

		p.play(time.Second)
		assert.Len(t, p.plays(), 3, "playing again after a stop starts a new play")
	})
}

// TestCountReconnecting covers a stream that redials, whose silence is not heard.
func TestCountReconnecting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		station := queue.Entry{ID: 1, Item: queue.Item{
			Source: "radio", Ref: "https://radio.example/live",
			Title: "Live",
		}}
		p := newPlayer(t, station)

		p.open(1, 0, 0)
		p.play(20 * time.Second)

		p.st.Reconnecting = true
		p.play(time.Minute)
		assert.Empty(t, p.plays(), "a redial's silence is not heard")

		p.st.Reconnecting = false
		p.play(10 * time.Second)
		assert.Equal(t, []string{"Live"}, p.plays())
	})
}

// TestCountRevision covers the revision a play keeps, which is that of the stream heard first. A seek that opens
// the stream again after an edit of the source leaves the play as it was, and the next play has the new revision.
func TestCountRevision(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", time.Minute), entry(2, "Teardrop", time.Minute))

		p.st.Revision = 1
		p.open(1, time.Second, 0)
		p.play(10 * time.Second)

		p.st.Revision = 2
		p.play(40 * time.Second)
		p.open(2, time.Second, 0)
		p.play(40 * time.Second)

		heard := p.heard()
		require.Len(t, heard, 2)
		assert.Equal(t, int64(1), heard[0].Revision)
		assert.Equal(t, int64(2), heard[1].Revision)
	})
}
