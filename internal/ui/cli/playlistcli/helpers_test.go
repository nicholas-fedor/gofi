// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistcli

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// failingWriter fails every write.
type failingWriter struct{}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// Write fails.
//
// Returns:
//   - int: always 0.
//   - error: always errFull.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// song returns a server song's queue item.
//
// Parameters:
//   - title: the title, which the ref follows.
//
// Returns:
//   - playback.Item: the item.
func song(title string) playback.Item {
	return playback.Item{
		Source: "navidrome:3", Ref: "tr-" + title, Title: title, Artist: "Massive Attack", Album: "Mezzanine",
		AlbumRef: "al-1", Format: playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0},
		Gain: playback.Gain{}, Year: 1998, Disc: 0, Number: 1, TrackCount: 0, Duration: 3*time.Minute + 5*time.Second,
	}
}

// fip returns a radio station's queue item.
//
// Returns:
//   - playback.Item: the item.
func fip() playback.Item {
	return playback.Item{
		Source: "radio", Ref: "https://ice.example/fip.mp3", Title: "FIP", Artist: "", Album: "", AlbumRef: "",
		Format: playback.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: playback.Gain{}, Year: 0,
		Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}
}

// saveQueue saves a queue to a data directory, as a gofi that quit leaves it, with the item at
// current playing.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - current: the index of the current item, or -1 for none.
//   - items: the items, in added order, which is also their play order.
func saveQueue(t *testing.T, data string, current int, items ...playback.Item) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	order := make([]int, 0, len(items))
	for i := range items {
		order = append(order, i)
	}

	saved := playback.Saved{
		Items: items, Order: order, Current: current, Position: 0, Volume: 1, Repeat: playback.RepeatOff,
		Shuffle: false,
	}

	require.NoError(t, resume.Save(t.Context(), sess.Store, &saved))
	require.NoError(t, sess.Close())
}

// readOnly opens a data directory's database for reading for the length of the test.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - *session.Session: the session.
func readOnly(t *testing.T, data string) *session.Session {
	t.Helper()

	sess, err := session.OpenReadOnly(t.Context(), data)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	return sess
}
