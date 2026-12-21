// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import "time"

// WatchStatus is how the running gofi follows changes in the music folders.
type WatchStatus struct {
	// Folders holds how each music folder is kept current, in the order the settings list them, or
	// is nil while watching is off or there is no music folder.
	Folders []WatchedFolder
	// PollEvery is the time between checks of the folders gofi cannot watch. It is 0 while gofi
	// watches every folder, or none.
	PollEvery time.Duration
	// Watching reports whether gofi watches every music folder for changes.
	Watching bool
	// Missing reports whether a music folder is missing, such as an unmounted share. gofi keeps its
	// tracks and checks it on a timer until it has files again.
	Missing bool
}

// WatchedFolder is how the running gofi follows changes in one music folder.
type WatchedFolder struct {
	// Root is the music folder.
	Root string
	// State is how the folder is kept current.
	State FolderState
}

// FolderState is how one music folder is kept current.
type FolderState int

// ScanResult summarizes a scan of the music folders.
type ScanResult struct {
	// Errors holds the first per-file errors.
	Errors []error
	// Missing lists folders that could not be opened.
	//
	// It also lists folders that are empty while the index has tracks under them. It lists folders
	// where a file's read stalled too, such as on a share that stopped answering. Their tracks are
	// kept, so an unmounted drive does not empty the library.
	Missing []string
	// Added is how many tracks the scan added.
	Added int
	// Updated is how many tracks the scan read again because their files changed.
	Updated int
	// Removed is how many tracks the scan removed because their files are gone.
	Removed int
	// Unchanged is how many tracks the scan found as they were.
	Unchanged int
	// Failed is how many files the scan could not read.
	Failed int
}

// FileCount is how many audio files a scan of some music folders would read.
type FileCount struct {
	// Missing lists the folders that could not be opened, in the order given.
	Missing []string
	// Files is how many audio files a scan would read.
	Files int
}

// The ways gofi follows changes in a music folder.
const (
	// FolderWatched is a folder watched for changes.
	FolderWatched FolderState = iota + 1
	// FolderPolled is a folder gofi cannot watch, such as one on a network share, and checks on a
	// timer.
	FolderPolled
	// FolderMissing is a folder that is missing, such as an unmounted share. gofi keeps its tracks
	// and checks it on a timer until it has files again.
	FolderMissing
)
