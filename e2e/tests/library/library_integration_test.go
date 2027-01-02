// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package library_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestLibraryWatch covers how the running gofi follows changes to the local files:
//   - it rescans the music folder once it starts.
//   - an album folder copied into the folder while gofi runs shows in Albums and the sidebar's
//     count.
//   - the album goes once its folder is deleted.
//   - the Local card says the folder is watched.
func TestLibraryWatch(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	tui.WaitFor(t, "╭─ Albums 3 ", suite.ScreenTimeout)
	suite.WaitLog(t, sb, "rescanned the music folders", suite.WatchTimeout)

	album := fixture.Album{Title: "Dummy", Artist: "Portishead", Year: 1994, Plays: 0, Tracks: []fixture.Track{
		{Title: "Mysterons", Length: 5*time.Minute + 2*time.Second},
		{Title: "Sour Times", Length: 4*time.Minute + 11*time.Second},
	}}

	// The album is written outside the music folder and copied in.
	staging := t.TempDir()
	require.NoError(t, fixture.WriteLibrary(staging, []fixture.Album{album}))
	require.NoError(t, os.CopyFS(filepath.Join(sb.Music, album.Artist), os.DirFS(filepath.Join(staging, album.Artist))))

	tui.WaitForFunc(t, "the copied album", suite.ContainsAll("╭─ Albums 4 ", "Dummy", "Portishead"), suite.WatchTimeout)

	require.NoError(t, os.RemoveAll(filepath.Join(sb.Music, album.Artist)))

	tui.WaitForFunc(t, "the deleted album gone", func(screen []string) bool {
		return terminal.Contains(screen, "╭─ Albums 3 ") && !terminal.Contains(screen, "Dummy")
	}, suite.WatchTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the Local card", suite.ContainsAll("╭─ Local ─ files", "3 albums", "watching for changes", "ready"),
		suite.ScreenTimeout)
}

// TestLibraryArticles covers a change of the articles names sort without while gofi lists the
// artists. The open list takes the new order with no key pressed.
func TestLibraryArticles(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	tui.Press(terminal.ViewArtists)
	tui.WaitForFunc(t, "Massive Attack under M", suite.InOrder("││ Björk", "││ Massive Attack"), suite.ScreenTimeout)

	_, err := tui.Term().Sandbox().Run(t.Context(), "", "config", "set", "library.articles", "Massive")
	require.NoError(t, err)

	tui.WaitForFunc(t, "Massive Attack under A", suite.InOrder("││ Massive Attack", "││ Björk"), suite.ScreenTimeout)
}

// TestLibraryMissingFolder covers a music folder that is empty when gofi starts while the index has
// its tracks. The albums stay, and the Local card says the folder is missing and its tracks are
// kept.
func TestLibraryMissingFolder(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", func(_ context.Context, sb *harness.Sandbox) error {
		// The share's files go elsewhere and its empty mount point stays, such as when it is
		// unmounted.
		err := os.Rename(sb.Music, sb.Music+"-share")
		if err != nil {
			return err
		}

		return os.Mkdir(sb.Music, 0o700)
	})
	sb := tui.Term().Sandbox()

	suite.WaitLog(t, sb, "rescanned the music folders", suite.WatchTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the missing folder", suite.ContainsAll("╭─ Local ─ files", "3 albums", "folder missing · tracks kept"),
		suite.ScreenTimeout)
}
