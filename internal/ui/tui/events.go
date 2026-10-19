// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// Events tell the running TUI of the changes made outside it: by the gofi commands over the
// socket, the scans of the music folders and their watch. The keepers of what gofi keeps take
// its methods as the calls they make after each change. [Run] hands it the program, and a
// change told before then waits for the program to run, as [tea.Program.Send] waits.
type Events struct {
	// ready closes once the program is attached.
	ready chan struct{}
	// send hands a message to the program, once ready closes.
	send func(tea.Msg)
}

// NewDiscardEvents returns the events of a gofi that runs without the TUI, such as gofi serve.
// Nothing shows the changes, so each one is dropped at once.
//
// Returns:
//   - *Events: the events, which never wait.
func NewDiscardEvents() *Events {
	ready := make(chan struct{})
	close(ready)

	return &Events{ready: ready, send: nil}
}

// NewEvents returns the events of a TUI that is not running yet.
//
// Returns:
//   - *Events: the events, which wait for [Run] to attach the program.
func NewEvents() *Events {
	return &Events{ready: make(chan struct{}), send: nil}
}

// FavoritesChanged tells the TUI that a gofi favorite command changed the favorites.
func (e *Events) FavoritesChanged() {
	e.tell(favoritesChangedMsg{})
}

// HistoryChanged tells the TUI that a play was recorded or a gofi history command changed the
// plays.
func (e *Events) HistoryChanged() {
	e.tell(historyChangedMsg{})
}

// PlaylistsChanged tells the TUI that a gofi playlist command changed gofi's own playlists.
func (e *Events) PlaylistsChanged() {
	e.tell(playlistsChangedMsg{})
}

// ScanProgress tells the TUI how far a whole scan of the music folders has come.
//
// Parameters:
//   - percent: how far the scan has come, from 0 to 100.
//   - running: whether the scan runs. The last call of a scan says it ended.
func (e *Events) ScanProgress(percent int, running bool) {
	e.tell(scanProgressMsg{percent: percent, running: running})
}

// Scanned tells the TUI that a scan of the music folders ended.
//
// Parameters:
//   - changed: whether the scan added, changed or removed a track.
func (e *Events) Scanned(changed bool) {
	e.tell(libraryScannedMsg{err: nil, changed: changed})
}

// SearchChanged tells the TUI that a gofi source command put a source in search or took it out.
//
// Parameters:
//   - key: the source's key.
//   - on: whether a search of every source asks it.
func (e *Events) SearchChanged(key string, on bool) {
	e.tell(sourcesview.SearchMsg{Err: nil, Key: key, On: on})
}

// StationsChanged tells the TUI that a gofi radio command changed the stations.
func (e *Events) StationsChanged() {
	e.tell(stationsChangedMsg{})
}

// WatchStatus tells the TUI how the running gofi keeps the music folders current.
//
// Parameters:
//   - status: how the folders are kept current.
func (e *Events) WatchStatus(status watch.Status) {
	e.tell(libraryWatchMsg{status: status})
}

// attach hands the events the program's send, once, before the program runs.
//
// Parameters:
//   - send: hands a message to the program, such as [tea.Program.Send].
func (e *Events) attach(send func(tea.Msg)) {
	e.send = send
	close(e.ready)
}

// tell hands msg to the program once it is attached, or drops it when the events discard.
//
// Parameters:
//   - msg: the message.
func (e *Events) tell(msg tea.Msg) {
	<-e.ready

	if e.send != nil {
		e.send(msg)
	}
}
