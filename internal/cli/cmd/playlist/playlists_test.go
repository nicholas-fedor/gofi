// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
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
//   - error: always the failure of a full disk.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// song returns a server song's queue item.
//
// Parameters:
//   - title: the title, which the ref follows.
//
// Returns:
//   - queue.Item: the item.
func song(title string) queue.Item {
	return queue.Item{
		Source: "subsonic:3", Ref: "tr-" + title, Title: title, Artist: "Massive Attack", Album: "Mezzanine",
		AlbumRef: "al-1", Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 0},
		Gain: audio.Gain{}, Year: 1998, Disc: 0, Number: 1, TrackCount: 0, Duration: 3*time.Minute + 5*time.Second,
	}
}

// fip returns a radio station's queue item.
//
// Returns:
//   - queue.Item: the item.
func fip() queue.Item {
	return queue.Item{
		Source: "radio", Ref: "https://ice.example/fip.mp3", Title: "FIP", Artist: "", Album: "", AlbumRef: "",
		Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Gain: audio.Gain{}, Year: 0,
		Disc: 0, Number: 0, TrackCount: 0, Duration: 0,
	}
}

// saveQueue saves a queue to a data directory, as a gofi that quit leaves it. The item at
// current is the one playing.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - current: the index of the current item, or -1 for none.
//   - items: the items, in added order, which is also their play order.
func saveQueue(t *testing.T, data string, current int, items ...queue.Item) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	order := make([]int, 0, len(items))
	for i := range items {
		order = append(order, i)
	}

	saved := queue.Saved{
		Items: items, Order: order, Current: current, Position: 0, Volume: 1, Repeat: queue.RepeatOff,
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

// TestEditAlone covers the changes without a running gofi, each reported:
//   - creating.
//   - adding the saved queue's current item and every item it holds, with the station left out.
//   - removing a position named twice, which removes one entry.
//   - moving and renaming.
//
// It also covers the database being left as the reports say.
func TestEditAlone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, 1, song("A"), song("B"), fip(), song("C"))

	require.NoError(t, createPlaylist(ctx, &out, data, "Road  Trip"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "road trip", queue.PickCurrent))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Road Trip", queue.PickQueue))
	require.NoError(t, removeFromPlaylist(ctx, &out, data, "Road Trip", []int{1, 1}))
	require.NoError(t, moveInPlaylist(ctx, &out, data, "Road Trip", 3, 1))
	require.NoError(t, renamePlaylist(ctx, &out, data, "road trip", "Night Drive"))

	assert.Equal(t, "Created Road Trip.\n"+
		"Added 1 track to Road Trip. It holds 1 track.\n"+
		"Added 3 tracks to Road Trip, leaving out 1 radio station. It holds 4 tracks.\n"+
		"Removed 1 entry from Road Trip. It holds 3 tracks.\n"+
		"Moved entry 3 of Road Trip to 1.\n"+
		"Renamed road trip to Night Drive.\n", out.String())

	lib := playlists.NewLibrary(readOnly(t, data).Store, queuetest.Empty, availability.New(readOnly(t, data).Store, os.Stat))

	playlist, err := lib.Find(ctx, "Night Drive")
	require.NoError(t, err)

	page, err := lib.Entries(ctx, playlist.ID, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	got := make([]string, 0, len(page.Items))
	for i := range page.Items {
		got = append(got, page.Items[i].Item.Title)
	}

	assert.Equal(t, []string{"C", "A", "B"}, got)
}

// TestEditRunning covers the changes while gofi runs. They go through the running gofi, which
// adds the items of its own queue. Its refusals come back with their messages. The database
// shows each change alongside it.
func TestEditRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	ctrl := remotemocks.NewMockController(t)
	sess := ipctest.ServePlaylists(t, data, ctrl)

	var out bytes.Buffer

	st := playback.State{
		Queue: []queue.Entry{{Item: song("A"), ID: 1}, {Item: song("B"), ID: 2}}, Current: 2,
		Status: playback.StatusPlaying,
	}
	ctrl.EXPECT().State(mock.Anything).Return(st, nil).Twice()

	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickCurrent))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))
	require.NoError(t, moveInPlaylist(ctx, &out, data, "Mix", 1, 3))
	require.NoError(t, removeFromPlaylist(ctx, &out, data, "Mix", []int{1, 2}))
	require.NoError(t, renamePlaylist(ctx, &out, data, "Mix", "Mix 2"))
	require.ErrorContains(t, createPlaylist(ctx, &out, data, "mix 2"), "a playlist with that name already exists")

	assert.Contains(t, out.String(), "Added 2 tracks to Mix. It holds 3 tracks.\n")
	assert.Contains(t, out.String(), "Removed 2 entries from Mix. It holds 1 track.\n")

	playlist, err := playlists.NewLibrary(sess.Store, queuetest.Empty, availability.New(sess.Store, os.Stat)).Find(ctx, "Mix 2")
	require.NoError(t, err)
	assert.Equal(t, 1, playlist.Count)
}
