// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favoritecli

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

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

// saveCurrent saves a queue of one local track to a data directory, as a gofi that quit leaves
// it.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
func saveCurrent(t *testing.T, data string) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	require.NoError(t, resume.Save(t.Context(), sess.Store, &playback.Saved{
		Items: []playback.Item{{
			Source: "local", Ref: "/music/Roads.flac", Title: "Roads", Artist: "Portishead", Album: "Dummy",
			Duration: 5 * time.Minute,
		}}, Order: []int{0}, Current: 0, Volume: 1, Repeat: playback.RepeatOff,
	}))
	require.NoError(t, sess.Close())
}

// TestAddRemove covers marking and unmarking the saved queue's current track and its artist
// without a running gofi, and the reports, whose output can fail.
func TestAddRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	saveCurrent(t, data)

	var out bytes.Buffer

	artist := favorites.Target{Station: "", Kind: favorites.KindArtist}

	require.NoError(t, Add(ctx, &out, data, artist))
	require.NoError(t, Remove(ctx, &out, data, artist))
	assert.Equal(t, "Added the artist Portishead to your favorites.\n"+
		"Removed the artist Portishead from your favorites.\n", out.String())

	err := Add(ctx, failingWriter{}, data, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.ErrorIs(t, err, errFull)

	err = Remove(ctx, &out, data, favorites.Target{Station: "Groove Salad", Kind: favorites.KindStation})
	require.Error(t, err, "no station has the name")
}

// TestDescribe covers how a favorite is named: by its title and artist, by its title alone
// without an artist, and an artist by its name.
func TestDescribe(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Roads by Portishead", describe(&favorites.Favorite{
		Kind: favorites.KindTrack, Title: "Roads", Artist: "Portishead",
	}))
	assert.Equal(t, "Groove Salad", describe(&favorites.Favorite{Kind: favorites.KindStation, Title: "Groove Salad"}))
	assert.Equal(t, "Portishead", describe(&favorites.Favorite{Kind: favorites.KindArtist, Title: "Portishead"}))
}
