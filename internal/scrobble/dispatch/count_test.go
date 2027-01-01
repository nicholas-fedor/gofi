// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestCountHalf covers a track of six minutes, which is reported as playing when it starts and
// counts once half of it played, not a second before.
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

// TestCountRules covers when a play counts, by its track's length:
//   - the 30 s minimum.
//   - the 4-minute cap.
//   - a length unknown until the decoder gives it.
//   - a length never known.
//   - a track under 30 s never counts.
//
// Snapshots five seconds apart count the same.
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

// TestCountLoading covers a track that takes a minute to open, whose play starts once it plays, not
// while it opens.
func TestCountLoading(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", time.Minute))

		p.st.Loading = true
		p.start(1, playback.StatusPlaying)
		time.Sleep(time.Minute)
		p.show()
		assert.Empty(t, p.events(), "an entry that opens is not playing yet")

		p.st.Loading = false
		p.show()

		taken, _ := p.box.take()
		require.Len(t, taken, 1)
		assert.Equal(t, eventStarted, taken[0].kind)
		assert.Equal(t, time.Now(), taken[0].at, "the play starts once it plays")

		p.play(29*second, second)
		assert.Empty(t, p.events(), "29 s played of the 30 s a minute-long track needs")

		p.play(second, second)
		assert.Equal(t, []string{"counted Angel"}, p.events())
	})
}

// TestCountPause covers a pause, whose time adds nothing, and the play counting once it has played
// long enough on either side of the pause.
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

// TestCountSeek covers seeks. A jump forward adds no played time, and neither does a jump back.
// Before the play counts, a jump back goes on with the same play.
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

// TestCountTrackChange covers moving to another entry, which ends the play of the first without
// counting and starts the play of the next with nothing played.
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

// TestCountRestart covers a track that starts over after it counted, whose new play counts again. A
// paused entry starts its play only once it plays.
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

// TestCountStop covers a stop, which ends the play's stretch. Playing again reports a start of the
// same play, which counts by the time played before and after.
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

// TestCountPodcast covers a podcast episode, which is no music play and is not reported even when
// it plays for a long time. The track after it counts as usual.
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

// TestCountRadio covers a live stream.
//
// Each title of the form Artist - Title is a play. It counts when the station replaces it after 30
// s of it were heard, or after 4 minutes, but not when the listener leaves the station before that.
// A title without an artist is no play.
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

// TestCountReconnecting covers a station that redials a dropped connection. The time the redial
// takes does not count as heard. The title counts only once 30 s of it were heard.
func TestCountReconnecting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, station(1))

		p.st.StreamTitle = "Bonobo - Kiara"
		p.start(1, playback.StatusPlaying)
		p.play(20*second, second)

		p.st.Reconnecting = true
		p.play(time.Minute, second)

		p.st.Reconnecting = false
		p.play(5*second, second)
		p.st.StreamTitle = "Air - La Femme d'Argent"
		p.show()
		assert.Equal(t, []string{"started Kiara", "stopped Kiara", "started La Femme d'Argent"}, p.events(),
			"a redial's silence is not heard")

		p.play(20*second, second)
		p.st.Reconnecting = true
		p.play(time.Minute, second)
		p.st.Reconnecting = false
		p.play(10*second, second)
		p.st.StreamTitle = "Moby - Porcelain"
		p.show()
		assert.Equal(t, []string{"counted La Femme d'Argent", "stopped La Femme d'Argent", "started Porcelain"},
			p.events(), "30 s heard around a redial count")
	})
}

// TestCountRevision covers the revision the events of a play have, which is that of the stream the play started
// with. A seek that opens the stream again after an edit of the source leaves it as it was.
func TestCountRevision(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		p := newPlayer(t, entry(1, "Angel", time.Minute))

		p.st.Loading = true
		p.start(1, playback.StatusPlaying)

		p.st.Loading, p.st.Revision = false, 1
		p.show()

		p.st.Revision = 2
		p.play(40*second, second)

		taken, _ := p.box.take()
		require.Len(t, taken, 2)

		for _, ev := range taken {
			assert.Equal(t, int64(1), ev.revision)
		}
	})
}
