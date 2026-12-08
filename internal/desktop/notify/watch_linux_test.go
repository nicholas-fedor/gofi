// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// watching runs a watcher in the test's bubble, with notifications on unless the settings say
// otherwise.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//   - out: the sender.
//   - cfg: the settings, or nil for notifications that are on.
//   - log: the logger.
//
// Returns:
//   - chan playback.State: the subscription, which the test fills and closes.
//   - chan struct{}: closed when the watch returns.
func watching(
	t *testing.T, out sender, cfg settings.Reader, log *zerolog.Logger,
) (chan playback.State, chan struct{}) {
	t.Helper()

	if cfg == nil {
		cfg = notificationsOn(t)
	}

	states, done := make(chan playback.State), make(chan struct{})

	go func() {
		_ = newWatcher(out, cfg, log).watch(t.Context(), states, nil)
		close(done)
	}()

	return states, done
}

// TestWatchRateLimit covers the rate limit:
//   - the first snapshot shows nothing.
//   - a new track shows at once.
//   - tracks within two seconds of a notification wait for the gap to end. The one playing at
//     its end shows, and the others do not.
//   - the same track never shows twice.
func TestWatchRateLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		out := &fakeSender{err: nil, list: nil}
		states, done := watching(t, out, nil, nopLog())
		start := time.Now()

		states <- *snapshot(playback.StatusPlaying, 1)
		states <- *snapshot(playback.StatusPlaying, 1)
		synctest.Wait()
		assert.Empty(t, out.sends(), "nothing shows at startup")

		states <- *snapshot(playback.StatusPlaying, 2)
		synctest.Wait()
		require.Len(t, out.sends(), 1)
		assert.Equal(t, sent{at: start, summary: "Track 2 · Artist", body: "Album · 2001"}, out.sends()[0])

		time.Sleep(500 * time.Millisecond)

		states <- *snapshot(playback.StatusPlaying, 3)
		states <- *snapshot(playback.StatusPlaying, 4)
		synctest.Wait()
		assert.Len(t, out.sends(), 1, "the gap holds both back")

		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		require.Len(t, out.sends(), 2)
		assert.Equal(t, sent{at: start.Add(minGap), summary: "Track 4 · Artist", body: "Album · 2001"},
			out.sends()[1], "the track playing when the gap ends shows")

		time.Sleep(time.Minute)

		states <- *snapshot(playback.StatusPaused, 4)
		states <- *snapshot(playback.StatusPlaying, 4)
		synctest.Wait()
		assert.Len(t, out.sends(), 2, "pausing and resuming the same track shows nothing")

		close(states)
		<-done
	})
}

// TestWatchPausedInGap covers a track that turns up within the gap and is paused when the gap
// ends. It shows nothing then, and shows at once when it plays again.
func TestWatchPausedInGap(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		out := &fakeSender{err: nil, list: nil}
		states, done := watching(t, out, nil, nopLog())

		states <- *snapshot(playback.StatusStopped, 0)
		states <- *snapshot(playback.StatusPlaying, 1)
		states <- *snapshot(playback.StatusPlaying, 2)
		states <- *snapshot(playback.StatusPaused, 2)

		time.Sleep(3 * time.Second)
		synctest.Wait()
		assert.Len(t, out.sends(), 1)

		states <- *snapshot(playback.StatusPlaying, 2)
		synctest.Wait()
		require.Len(t, out.sends(), 2)
		assert.Equal(t, "Track 2 · Artist", out.sends()[1].summary)

		close(states)
		<-done
	})
}

// TestWatchLoading covers a track that is slow to open. It shows nothing while it opens, and shows
// when it starts playing.
func TestWatchLoading(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		out := &fakeSender{err: nil, list: nil}
		states, done := watching(t, out, nil, nopLog())

		opening := snapshot(playback.StatusPlaying, 1)
		opening.Loading = true

		states <- *snapshot(playback.StatusStopped, 0)
		states <- *opening

		time.Sleep(10 * time.Second)
		synctest.Wait()
		assert.Empty(t, out.sends(), "a track that opens is not playing yet")

		states <- *snapshot(playback.StatusPlaying, 1)
		synctest.Wait()
		require.Len(t, out.sends(), 1)
		assert.Equal(t, "Track 1 · Artist", out.sends()[0].summary)

		close(states)
		<-done
	})
}

// TestWatchRadioTitles covers a radio station whose title changes every few hundred
// milliseconds. Notifications stay two seconds apart. The last title shows once the changes
// stop.
func TestWatchRadioTitles(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		out := &fakeSender{err: nil, list: nil}
		states, done := watching(t, out, nil, nopLog())

		station := snapshot(playback.StatusPlaying, 1)
		station.Queue[0].Item = queue.Item{
			Source: "radio", Ref: "groove", Title: "Groove Salad", Artist: "", Album: "",
			Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Year: 0, Duration: 0,
		}
		states <- *station

		for i := range 20 {
			time.Sleep(300 * time.Millisecond)

			station.StreamTitle = fmt.Sprintf("Artist - Song %d", i)
			states <- *station
		}

		time.Sleep(time.Minute)
		synctest.Wait()

		list := out.sends()
		require.NotEmpty(t, list)
		assert.LessOrEqual(t, len(list), 4, "six seconds of changes allow at most four")

		for i := 1; i < len(list); i++ {
			assert.GreaterOrEqual(t, list[i].at.Sub(list[i-1].at), minGap)
		}

		assert.Equal(t, sent{at: list[len(list)-1].at, summary: "Artist - Song 19 · Groove Salad", body: ""},
			list[len(list)-1])

		close(states)
		<-done
	})
}

// TestWatchSetting covers the notifications.enabled setting, read once for each new track:
//   - off shows nothing.
//   - a read failure shows nothing.
//   - on again shows the next track.
func TestWatchSetting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := mocks.NewMockReader(t)
		cfg.EXPECT().Get(mock.Anything, settings.NotificationsKey).Return(enabled(t, false), nil).Once()
		cfg.EXPECT().Get(mock.Anything, settings.NotificationsKey).
			Return(settings.Value{}, errors.New("database is locked")).Once()
		cfg.EXPECT().Get(mock.Anything, settings.NotificationsKey).Return(enabled(t, true), nil).Once()

		out := &fakeSender{err: nil, list: nil}
		states, done := watching(t, out, cfg, nopLog())

		states <- *snapshot(playback.StatusPlaying, 1)

		for _, id := range []uint64{2, 2, 2, 3, 3, 4} {
			ticked := snapshot(playback.StatusPlaying, id)
			ticked.Position = time.Second
			states <- *ticked
		}

		synctest.Wait()
		require.Len(t, out.sends(), 1)
		assert.Equal(t, "Track 4 · Artist", out.sends()[0].summary)

		close(states)
		<-done
	})
}

// TestWatchSendFailure covers a desktop that cannot show notifications. The first failure is
// logged at Info and the rest at Debug, so the log does not fill up.
func TestWatchSendFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var buf syncBuffer

		log := zerolog.New(&buf).Level(zerolog.DebugLevel)
		out := &fakeSender{err: errNoDaemon, list: nil}
		states, done := watching(t, out, nil, &log)

		states <- *snapshot(playback.StatusPlaying, 1)
		states <- *snapshot(playback.StatusPlaying, 2)

		time.Sleep(time.Minute)

		states <- *snapshot(playback.StatusPlaying, 3)
		synctest.Wait()

		assert.Len(t, out.sends(), 2)
		assert.Equal(t, 1, strings.Count(buf.String(), `"level":"info"`))
		assert.Equal(t, 1, strings.Count(buf.String(), `"level":"debug"`))

		close(states)
		<-done
	})
}

// TestWatchEnds covers the ends of a watch:
//   - a subscription closed before its first snapshot.
//   - a context that ends while the subscription is still open.
//   - a bus connection that closes, which ends the watch with an error so its supervisor
//     connects again.
func TestWatchEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		out := &fakeSender{err: nil, list: nil}
		w := newWatcher(out, mocks.NewMockReader(t), nopLog())

		closed := make(chan playback.State)
		close(closed)
		require.NoError(t, w.watch(t.Context(), closed, nil))

		ctx, cancel := context.WithCancel(t.Context())
		states := make(chan playback.State, 1)
		states <- *snapshot(playback.StatusPlaying, 1)

		done := make(chan error, 1)

		go func() { done <- w.watch(ctx, states, nil) }()

		synctest.Wait()
		cancel()
		require.NoError(t, <-done)

		lost := make(chan struct{})
		states <- *snapshot(playback.StatusPlaying, 1)

		go func() { done <- w.watch(t.Context(), states, lost) }()

		synctest.Wait()
		close(lost)
		require.ErrorIs(t, <-done, bus.ErrLost)

		assert.Empty(t, out.sends())
	})
}

// TestMessage covers the notification text. It holds the title and the artist, then the album
// and the year, and it leaves out what is unknown. A live stream's title comes with the station
// as the artist.
func TestMessage(t *testing.T) {
	t.Parallel()

	full := snapshot(playback.StatusPlaying, 1)

	bare := snapshot(playback.StatusPlaying, 1)
	bare.Queue[0].Item.Artist, bare.Queue[0].Item.Album, bare.Queue[0].Item.Year = "", "", 0

	yearOnly := snapshot(playback.StatusPlaying, 1)
	yearOnly.Queue[0].Item.Album = ""

	radio := snapshot(playback.StatusPlaying, 1)
	radio.Queue[0].Item.Title, radio.Queue[0].Item.Artist = "Groove Salad", ""
	radio.Queue[0].Item.Album, radio.Queue[0].Item.Year = "", 0
	radio.StreamTitle = "Boards of Canada - Dayvan Cowboy"

	// tests lists snapshots with the text they give.
	tests := []struct {
		st      *playback.State
		name    string
		summary string
		body    string
	}{
		{name: "full", st: full, summary: "Track 1 · Artist", body: "Album · 2001"},
		{name: "bare", st: bare, summary: "Track 1", body: ""},
		{name: "year only", st: yearOnly, summary: "Track 1 · Artist", body: "2001"},
		{name: "radio", st: radio, summary: "Boards of Canada - Dayvan Cowboy · Groove Salad", body: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			summary, body := message(tt.st)
			assert.Equal(t, tt.summary, summary)
			assert.Equal(t, tt.body, body)
		})
	}
}
