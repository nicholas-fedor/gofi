// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"sync"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// Hub hands the changes made outside the TUI to the TUI attached to it. The keepers of what gofi
// keeps take its methods as the calls they make after each change. A change told before the
// first TUI is attached waits for it, as a TUI program's Send waits for the program to run.
// While no TUI is attached after that, a change is dropped.
type Hub struct {
	// ready closes once the first TUI is attached.
	ready chan struct{}
	// send hands a change to the attached TUI, or is nil while none is attached.
	send func(Change)
	// once closes ready.
	once sync.Once
	// mu guards send.
	mu sync.Mutex
}

// NewDetachedHub returns the hub of gofi serve, which runs a TUI only while a terminal is
// attached. A change told while none is attached is dropped at once.
//
// Returns:
//   - *Hub: the hub, which never waits.
func NewDetachedHub() *Hub {
	hub := NewHub()
	hub.once.Do(func() { close(hub.ready) })

	return hub
}

// NewHub returns the hub of a TUI that is not running yet.
//
// Returns:
//   - *Hub: the hub, which waits for the first TUI to attach.
func NewHub() *Hub {
	return &Hub{ready: make(chan struct{}), send: nil, once: sync.Once{}, mu: sync.Mutex{}}
}

// Attach hands the hub a TUI's send, before the TUI runs.
//
// Parameters:
//   - send: hands a change to the TUI.
func (h *Hub) Attach(send func(Change)) {
	h.mu.Lock()

	h.send = send
	h.mu.Unlock()

	h.once.Do(func() { close(h.ready) })
}

// Detach takes the TUI away once it has stopped, so later changes are dropped.
func (h *Hub) Detach() {
	h.mu.Lock()

	h.send = nil
	h.mu.Unlock()
}

// FavoritesChanged tells the TUI that a gofi favorite command changed the favorites.
func (h *Hub) FavoritesChanged() {
	h.tell(change(KindFavorites))
}

// HistoryChanged tells the TUI that a play was recorded or a gofi history command changed the
// plays.
func (h *Hub) HistoryChanged() {
	h.tell(change(KindHistory))
}

// PlaylistsChanged tells the TUI that a gofi playlist command changed gofi's own playlists.
func (h *Hub) PlaylistsChanged() {
	h.tell(change(KindPlaylists))
}

// ScanProgress tells the TUI how far a whole scan of the music folders has come.
//
// Parameters:
//   - percent: how far the scan has come, from 0 to 100.
//   - running: whether the scan runs. The last call of a scan says it ended.
func (h *Hub) ScanProgress(percent int, running bool) {
	progress := change(KindProgress)

	progress.Percent, progress.Running = percent, running

	h.tell(progress)
}

// Scanned tells the TUI that a scan of the music folders ended.
//
// Parameters:
//   - changed: whether the scan added, changed or removed a track.
func (h *Hub) Scanned(changed bool) {
	scanned := change(KindScanned)

	scanned.Changed = changed

	h.tell(scanned)
}

// SearchChanged tells the TUI that a gofi source command put a source in search or took it out.
//
// Parameters:
//   - key: the source's key.
//   - on: whether a search of every source asks it.
func (h *Hub) SearchChanged(key string, on bool) {
	search := change(KindSearch)

	search.Key, search.On = key, on

	h.tell(search)
}

// StationsChanged tells the TUI that a gofi radio command changed the stations.
func (h *Hub) StationsChanged() {
	h.tell(change(KindStations))
}

// WatchStatus tells the TUI how the running gofi keeps the music folders current.
//
// Parameters:
//   - status: how the folders are kept current.
func (h *Hub) WatchStatus(status watch.Status) {
	watched := change(KindWatch)

	watched.Watch = status

	h.tell(watched)
}

// tell hands a change to the attached TUI, once the first TUI is attached, or drops it while
// none is.
//
// Parameters:
//   - change: the change.
func (h *Hub) tell(change Change) {
	<-h.ready

	h.mu.Lock()

	send := h.send
	h.mu.Unlock()

	if send != nil {
		send(change)
	}
}

// change returns a change of a kind, with no value in its other fields.
//
// Parameters:
//   - kind: what changed.
//
// Returns:
//   - Change: the change.
func change(kind Kind) Change {
	return Change{Watch: watch.Status{}, Key: "", Kind: kind, Percent: 0, Running: false, Changed: false, On: false}
}
