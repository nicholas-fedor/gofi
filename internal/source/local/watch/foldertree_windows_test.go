// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// TestTreeNotifierGone covers a watched folder that is removed, which is reported as removed.
func TestTreeNotifierGone(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	n := openTrees(t)

	require.NoError(t, n.Add(root))
	require.NoError(t, os.RemoveAll(root))
	await(t, n, fsnotify.Event{Name: root, Op: fsnotify.Remove})
	require.NoError(t, n.Remove(root))
}

// TestTreeNotifierOverflow covers more changes than Windows holds while none is read. They are
// reported as an overflow, and later changes are seen again.
func TestTreeNotifierOverflow(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	n := openTrees(t)
	require.NoError(t, n.Add(root))

	for i := range 2000 {
		require.NoError(t, os.WriteFile(filepath.Join(root, fmt.Sprintf("%0100d.flac", i)), nil, 0o600))
	}

	deadline := time.After(realTimeout)

	for overflowed := false; !overflowed; {
		select {
		case <-n.Events():
		case err := <-n.Errors():
			require.ErrorIs(t, err, fsnotify.ErrEventOverflow)

			overflowed = true
		case <-deadline:
			require.FailNow(t, "no overflow reported")
		}
	}

	added := filepath.Join(root, "after.flac")
	require.NoError(t, os.WriteFile(added, nil, 0o600))
	await(t, n, fsnotify.Event{Name: added, Op: fsnotify.Create})
}

// TestTreeNotifierMoved covers a watched folder that is renamed, which is reported as removed even
// when a new folder took its place.
func TestTreeNotifierMoved(t *testing.T) {
	t.Parallel()

	root := musicFolder(t)
	n := openTrees(t)
	n.check = 200 * time.Millisecond

	require.NoError(t, n.Add(root))
	require.NoError(t, os.Rename(root, root+" old"))
	require.NoError(t, os.Mkdir(root, 0o700))
	await(t, n, fsnotify.Event{Name: root, Op: fsnotify.Remove})
	require.NoError(t, n.Remove(root))
}

// TestReadFailure covers changes the system could not record, which are an overflow, and any other
// failure, which keeps its cause.
func TestReadFailure(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, readFailure(windows.ERROR_NOTIFY_ENUM_DIR), fsnotify.ErrEventOverflow)
	require.ErrorIs(t, readFailure(windows.ERROR_ACCESS_DENIED), windows.ERROR_ACCESS_DENIED)
	require.NotErrorIs(t, readFailure(windows.ERROR_ACCESS_DENIED), fsnotify.ErrEventOverflow)
}
