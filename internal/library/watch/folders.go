// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

// Folder is how the running gofi keeps one music folder current.
type Folder struct {
	// Root is the music folder, as the library.paths setting holds it.
	Root string
	// State is how the folder is kept current.
	State FolderState
}

// FolderState is how one music folder is kept current.
type FolderState int

// How a music folder is kept current.
const (
	// FolderWatched is a folder watched for changes.
	FolderWatched FolderState = iota + 1
	// FolderPolled is a folder gofi cannot watch, such as one on a network share, which it
	// checks on a timer.
	FolderPolled
	// FolderMissing is a folder that is missing, such as a share that is not mounted. Its
	// tracks are kept, and it is checked on a timer until it holds files again.
	FolderMissing
)
