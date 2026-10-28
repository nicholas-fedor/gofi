// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
)

// Local returns what the local files are doing, as the watch and the scans last reported it.
//
// Returns:
//   - LocalActivity: the activity, whose folders are a copy.
func (s *State) Local() sourcecard.LocalActivity {
	activity := s.local

	activity.Folders = slices.Clone(s.local.Folders)

	return activity
}

// Scan takes in how far a whole scan of the music folders has come.
//
// Parameters:
//   - running: whether the scan runs.
//   - percent: how far it has come, from 0 to 100.
func (s *State) Scan(running bool, percent int) {
	s.local.Scanning, s.local.Percent = running, percent
}

// Watch takes in how the music folders are kept current, as the watch reports it.
//
// Parameters:
//   - status: the watch's report.
func (s *State) Watch(status *watch.Status) {
	s.local.Watching = status.Watching
	s.local.Poll = int(status.PollEvery / time.Minute)
	s.local.Missing = status.Missing
	s.local.Folders = slices.Clone(status.Folders)
}
