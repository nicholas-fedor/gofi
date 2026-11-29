// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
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
)

// startCount starts counting the folders as the dialog opens. The count runs under a context of its
// own, which the next change of the folders cancels.
//
// Returns:
//   - tea.Cmd: the count, which delivers its outcome to Land, or nil when no folder is given.
func (d *firstRun) startCount() tea.Cmd {
	d.stopCount()

	folders := d.folderTexts()
	if len(folders) == 0 {
		d.count = folderCount{files: 0, state: countNone}

		return nil
	}

	ctx, cancel := context.WithCancel(d.rt.Ctx)
	setup, gen := d.deps.Setup, d.gen

	d.cancel = cancel
	d.count = folderCount{files: 0, state: countRunning}

	return func() tea.Msg {
		found, err := setup.CountFiles(ctx, folders)

		return countedMsg{err: err, files: found.Files, gen: gen, missing: len(found.Missing) == len(folders)}
	}
}

// landCount takes in the outcome of a count. One the folders changed since is dropped, and a
// failed one shows no count.
//
// Parameters:
//   - msg: the outcome.
func (d *firstRun) landCount(msg *countedMsg) {
	if msg.gen != d.gen {
		return
	}

	d.stopCount()

	switch {
	case msg.err != nil:
		d.count = folderCount{files: 0, state: countNone}
	case msg.missing:
		d.count = folderCount{files: 0, state: countMissing}
	default:
		d.count = folderCount{files: msg.files, state: countDone}
	}
}

// recount stops the count in flight at once and counts the folders again after a pause, unless
// they change again first.
//
// Returns:
//   - tea.Cmd: the pause, which delivers a tickMsg.
func (d *firstRun) recount() tea.Cmd {
	d.stopCount()

	d.gen++

	d.count = folderCount{files: 0, state: countRunning}

	gen := d.gen

	return tea.Tick(countDebounce, func(time.Time) tea.Msg { return tickMsg{gen: gen} })
}

// stopCount stops the count in flight, if any.
func (d *firstRun) stopCount() {
	if d.cancel != nil {
		d.cancel()

		d.cancel = nil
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
		return status.FolderMissingCopy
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
