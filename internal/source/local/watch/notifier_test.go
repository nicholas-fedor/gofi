// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFSNotifier covers the notifier backed by fsnotify:
//   - a watched folder reports a new file.
//   - a watch dropped twice says it is gone.
//   - closing it closes its channels.
func TestFSNotifier(t *testing.T) {
	t.Parallel()

	n, err := openFS()
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, n.Add(dir))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.flac"), []byte("x"), 0o600))

	select {
	case event := <-n.Events():
		assert.Equal(t, filepath.Join(dir, "a.flac"), event.Name)
		assert.True(t, event.Has(fsnotify.Create))
	case <-time.After(5 * time.Second):
		t.Fatal("no change reported")
	}

	require.NoError(t, n.Remove(dir))
	require.ErrorIs(t, n.Remove(dir), fsnotify.ErrNonExistentWatch)
	require.NoError(t, n.Close())

	_, open := <-n.Errors()
	assert.False(t, open)
}
