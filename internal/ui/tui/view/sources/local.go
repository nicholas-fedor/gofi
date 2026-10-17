// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// LocalActivity is what the local files are doing: a scan, and keeping the folders current by
// watching them or checking them on a timer.
type LocalActivity struct {
	// Folders holds how each music folder is kept current, as the watch last reported it.
	Folders []watch.Folder
	// Percent is how far the scan has come, from 0 to 100.
	Percent int
	// Poll is the minutes between checks of the folders gofi cannot watch, or 0 while it watches
	// every folder, or none.
	Poll int
	// Scanning reports whether a scan is running.
	Scanning bool
	// Watching reports whether every folder is watched for changes.
	Watching bool
	// Missing reports whether a folder is missing, such as a share that is not mounted, whose
	// tracks are kept.
	Missing bool
}

// Copy of how the music folders are kept current, which the Local card and the Settings view's
// Library section show.
const (
	// WatchingCopy says the music folders are watched for changes.
	WatchingCopy = "watching for changes"
	// MissingFolderCopy says a music folder is missing, such as a share that is not mounted.
	MissingFolderCopy = "folder missing"
	// MinutesUnit follows the minutes between checks of the folders gofi cannot watch.
	MinutesUnit = " min"
	// pollingLead says a music folder gofi cannot watch is checked on a timer, before the
	// minutes between checks.
	pollingLead = "checking every "
)

// Polling says a music folder gofi cannot watch is checked on a timer, such as checking every
// 15 min.
//
// Parameters:
//   - minutes: the minutes between checks.
//
// Returns:
//   - string: the copy.
func Polling(minutes int) string {
	return pollingLead + strconv.Itoa(minutes) + MinutesUnit
}

// Local returns what the local files are doing, as the watch and the scans last reported it.
//
// Returns:
//   - LocalActivity: the activity, whose folders are a copy.
func (s *State) Local() LocalActivity {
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
