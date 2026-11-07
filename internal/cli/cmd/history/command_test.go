// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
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

// played keeps n plays in a data directory, as a gofi that quit leaves them.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - n: how many plays.
func played(t *testing.T, data string, n int) {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	for i := range n {
		require.NoError(t, history.NewLog(sess.Store).Record(t.Context(), &history.Heard{
			Started: time.Unix(int64(i)*60, 0), StreamTitle: "", Heard: 30 * time.Second,
			Item: queue.Item{Source: "podcast", Ref: "7", Title: "Bonus", Artist: "Gofi Radio", Duration: time.Hour},
		}))
	}

	require.NoError(t, sess.Close())
}
