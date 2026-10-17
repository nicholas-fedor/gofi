// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// countState is where the count of the Welcome dialog's folders stands.
type countState int

// folderCount is how many audio files the Welcome dialog's folders hold, as the count line
// shows it.
type folderCount struct {
	// files is how many audio files the folders hold.
	files int
	// state is where the count stands.
	state countState
}

// countTickMsg ends the pause after a folder changed, when the count starts unless the folders
// changed again.
type countTickMsg struct {
	// gen is the count's number.
	gen uint64
}

// filesCountedMsg delivers the outcome of a count.
type filesCountedMsg struct {
	// err is the failure, such as the count being stopped, or nil.
	err error
	// files is how many audio files the folders hold.
	files int
	// gen is the count's number.
	gen uint64
	// missing reports whether no folder could be opened.
	missing bool
}

// Where a count stands.
const (
	// countNone shows no count, as when no folder is given.
	countNone countState = iota
	// countRunning is a count in flight.
	countRunning
	// countDone is a count that found the files.
	countDone
	// countMissing is a count whose folders are all missing.
	countMissing
)

// Copy and timing of the count line.
const (
	// countDebounce is how long a changed folder waits before it is counted, so typing a path
	// walks only the folder it ends at.
	countDebounce = 250 * time.Millisecond
	// filesFoundCopy follows the number of files found.
	filesFoundCopy = " audio files found"
	// fileFoundCopy follows a count of one file.
	fileFoundCopy = " audio file found"
	// countingCopy shows while the count runs.
	countingCopy = "Counting audio files…"
	// folderMissingCopy shows when no folder could be opened.
	folderMissingCopy = "Folder not found"
)

// countNow starts counting the folders under a context of their own, which the next change of
// the folders cancels.
//
// Returns:
//   - tea.Cmd: the count, which delivers a filesCountedMsg, or nil when no folder is given.
func (w *welcomeState) countNow() tea.Cmd {
	w.stopCount()

	folders := w.folderTexts()
	if len(folders) == 0 {
		w.count = folderCount{files: 0, state: countNone}

		return nil
	}

	ctx, cancel := context.WithCancel(w.parent)
	setup, gen := w.setup, w.gen

	w.cancel = cancel
	w.count = folderCount{files: 0, state: countRunning}

	return func() tea.Msg {
		found, err := setup.CountFiles(ctx, folders)

		return filesCountedMsg{err: err, files: found.Files, gen: gen, missing: len(found.Missing) == len(folders)}
	}
}

// landCount takes in the outcome of a count. One the folders changed since is dropped, and a
// failed one shows no count.
//
// Parameters:
//   - msg: the outcome.
func (w *welcomeState) landCount(msg *filesCountedMsg) {
	if msg.gen != w.gen {
		return
	}

	w.stopCount()

	switch {
	case msg.err != nil:
		w.count = folderCount{files: 0, state: countNone}
	case msg.missing:
		w.count = folderCount{files: 0, state: countMissing}
	default:
		w.count = folderCount{files: msg.files, state: countDone}
	}
}

// recount stops the count in flight at once and counts the folders again after a pause, unless
// they change again first.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a countTickMsg.
func (w *welcomeState) recount() tea.Cmd {
	w.stopCount()

	w.gen++

	w.count = folderCount{files: 0, state: countRunning}

	gen := w.gen

	return tea.Tick(countDebounce, func(time.Time) tea.Msg { return countTickMsg{gen: gen} })
}

// stopCount stops the count in flight, if any.
func (w *welcomeState) stopCount() {
	if w.cancel != nil {
		w.cancel()

		w.cancel = nil
	}
}

// countText returns the count line, such as "8,412 audio files found".
//
// Returns:
//   - string: the line, or "" when there is no count to show.
func (c *folderCount) countText() string {
	switch c.state {
	case countRunning:
		return countingCopy
	case countMissing:
		return folderMissingCopy
	case countDone:
		if c.files == 1 {
			return format.Thousands(c.files) + fileFoundCopy
		}

		return format.Thousands(c.files) + filesFoundCopy
	case countNone:
		return ""
	default:
		return ""
	}
}
