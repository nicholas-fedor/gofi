// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// watchTimeout covers the watch's debounce, the rescan and the frame that lists its albums.
const watchTimeout = 15 * time.Second

// waitLog waits until the gofi log holds text, failing the test with the log when it does not
// within timeout.
func waitLog(t *testing.T, sb *harness.Sandbox, text string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for !strings.Contains(sb.Log(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("the log never said %q:\n%s", text, sb.Log())
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// TestLibraryWatch covers the running gofi keeping the local files current:
//   - it rescans the music folder once it starts.
//   - an album folder copied into the folder while gofi runs shows in Albums and the sidebar's
//     count.
//   - the album goes once its folder is deleted.
//   - the Local card says the folder is watched.
func TestLibraryWatch(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	sb := tui.Sandbox()

	tui.WaitFor(t, "╭─ Albums 3 ", screenTimeout)
	waitLog(t, sb, "rescanned the music folders", watchTimeout)

	album := fixture.Album{Title: "Dummy", Artist: "Portishead", Year: 1994, Plays: 0, Tracks: []fixture.Track{
		{Title: "Mysterons", Length: 5*time.Minute + 2*time.Second},
		{Title: "Sour Times", Length: 4*time.Minute + 11*time.Second},
	}}

	// The album is written outside the music folder and copied in, as a user copies an album.
	staging := t.TempDir()
	require.NoError(t, fixture.WriteLibrary(staging, []fixture.Album{album}))
	require.NoError(t, os.CopyFS(filepath.Join(sb.Music, album.Artist), os.DirFS(filepath.Join(staging, album.Artist))))

	tui.WaitForFunc(t, "the copied album", containsAll("╭─ Albums 4 ", "Dummy", "Portishead"), watchTimeout)

	require.NoError(t, os.RemoveAll(filepath.Join(sb.Music, album.Artist)))

	tui.WaitForFunc(t, "the deleted album gone", func(screen []string) bool {
		return terminal.Contains(screen, "╭─ Albums 3 ") && !terminal.Contains(screen, "Dummy")
	}, watchTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the Local card", containsAll("╭─ Local ─ files", "3 albums", "watching for changes", "ready"),
		screenTimeout)
}

// TestLibraryMissingFolder covers a music folder that is empty when gofi starts while the index
// holds its tracks, as the mount point of a share that is not mounted is. The albums stay, and
// the Local card says the folder is missing and its tracks are kept.
func TestLibraryMissingFolder(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", func(_ context.Context, sb *harness.Sandbox) error {
		// The share's files go elsewhere and its empty mount point stays, as when it is
		// unmounted.
		err := os.Rename(sb.Music, sb.Music+"-share")
		if err != nil {
			return err
		}

		return os.Mkdir(sb.Music, 0o700)
	})
	sb := tui.Sandbox()

	waitLog(t, sb, "rescanned the music folders", watchTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the missing folder", containsAll("╭─ Local ─ files", "3 albums", "folder missing · tracks kept"),
		screenTimeout)
}
