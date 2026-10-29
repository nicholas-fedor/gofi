// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
)

// TestPolling covers the copy of a folder gofi checks on a timer.
func TestPolling(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "checking every 15 min", sourcecard.Polling(15))
}

// TestLocalActivity covers what the local files are doing as the scans and the watch report it:
//   - a scan's progress.
//   - the watch's folders, its checks in whole minutes and a missing folder.
//   - Local handing back a copy of the folders.
func TestLocalActivity(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))
	folders := []source.WatchedFolder{{Root: "/mnt/nas/music", State: source.FolderMissing}}

	s.Scan(true, 62)
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: nil, Percent: 62, Poll: 0, Scanning: true, Watching: false, Missing: false,
	}, s.Local())

	s.Scan(false, 100)
	s.Watch(&source.WatchStatus{Folders: folders, PollEvery: 15 * time.Minute, Watching: false, Missing: true})

	local := s.Local()
	assert.Equal(t, sourcecard.LocalActivity{
		Folders: folders, Percent: 100, Poll: 15, Scanning: false, Watching: false, Missing: true,
	}, local)

	local.Folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Local hands back a copy")

	folders[0].Root = "/elsewhere"
	assert.Equal(t, "/mnt/nas/music", s.Local().Folders[0].Root, "Watch keeps a copy")
}
