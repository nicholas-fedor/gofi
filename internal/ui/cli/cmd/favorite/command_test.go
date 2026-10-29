// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// failingWriter fails every write.
type failingWriter struct{}

// errFull is what a full disk fails a write with.
var errFull = errors.New("disk full")

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Write fails.
//
// Returns:
//   - int: always 0.
//   - error: always the failure of a full disk.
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
