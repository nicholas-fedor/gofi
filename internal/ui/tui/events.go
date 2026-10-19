// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// Events tell the running TUI of the changes made outside it: by the gofi commands over the
// socket, the scans of the music folders and their watch. The keepers of what gofi keeps take
// its methods as the calls they make after each change. [Run] attaches each program it runs,
// and a change told before the first one waits for it to run, as [tea.Program.Send] waits.
// While no program is attached after that, a change is dropped.
type Events struct {
	// ready closes once the first program is attached.
	ready chan struct{}
	// send hands a message to the attached program, or is nil while none is attached.
	send func(tea.Msg)
	// once closes ready.
	once sync.Once
	// mu guards send.
	mu sync.Mutex
}

// NewDetachedEvents returns the events of gofi serve, which runs a TUI only while a terminal is
// attached. A change told while none is attached is dropped at once.
//
// Returns:
//   - *Events: the events, which never wait.
func NewDetachedEvents() *Events {
	events := NewEvents()
	events.once.Do(func() { close(events.ready) })

	return events
}

// NewEvents returns the events of a TUI that is not running yet.
//
// Returns:
//   - *Events: the events, which wait for [Run] to attach the first program.
func NewEvents() *Events {
	return &Events{ready: make(chan struct{}), send: nil, once: sync.Once{}, mu: sync.Mutex{}}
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

// attach hands the events a program's send, before the program runs.
//
// Parameters:
//   - send: hands a message to the program, such as [tea.Program.Send].
func (e *Events) attach(send func(tea.Msg)) {
	e.mu.Lock()

	e.send = send
	e.mu.Unlock()

	e.once.Do(func() { close(e.ready) })
}

// detach takes the program away once it has stopped, so later changes are dropped.
func (e *Events) detach() {
	e.mu.Lock()

	e.send = nil
	e.mu.Unlock()
}

// tell hands msg to the attached program, once the first program is attached, or drops it while
// none is.
//
// Parameters:
//   - msg: the message.
func (e *Events) tell(msg tea.Msg) {
	<-e.ready

	e.mu.Lock()

	send := e.send
	e.mu.Unlock()

	if send != nil {
		send(msg)
	}
}
