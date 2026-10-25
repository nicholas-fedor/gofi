// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"sync"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// Hub hands the changes made outside the TUI to the TUI attached to it. The keepers of what gofi
// keeps take its methods as the calls they make after each change, and no call ever waits. A
// change told before the first TUI runs is kept for it, the latest of each kind, and
// [Hub.Replay] hands the kept changes over once the TUI runs. While no TUI is attached after
// that, a change is dropped.
type Hub struct {
	// send hands a change to the attached TUI, or is nil while none is attached.
	send func(Change)
	// kept are the changes told before the first replay, the latest of each kind, in order.
	kept []Change
	// mu guards send, kept and keeping.
	mu sync.Mutex
	// keeping reports whether changes are kept for a TUI that has not run yet.
	keeping bool
}

// NewDetachedHub returns the hub of gofi serve, which runs a TUI only while a terminal is
// attached. A change told while none is attached is dropped at once.
//
// Returns:
//   - *Hub: the hub, which never waits.
func NewDetachedHub() *Hub {
	return &Hub{send: nil, kept: nil, mu: sync.Mutex{}, keeping: false}
}

// NewHub returns the hub of a TUI that is not running yet.
//
// Returns:
//   - *Hub: the hub, which waits for the first TUI to attach.
func NewHub() *Hub {
	return &Hub{send: nil, kept: nil, mu: sync.Mutex{}, keeping: true}
}

// Attach hands the hub a TUI's send, before the TUI runs.
//
// Parameters:
//   - send: hands a change to the TUI.
func (h *Hub) Attach(send func(Change)) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.send = send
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

// Replay hands the changes kept before the TUI ran to the attached TUI, in order and ahead of
// any change told meanwhile, then lets later changes go straight to it. It is for the TUI's
// first run, once its program takes messages, and does nothing after that.
func (h *Hub) Replay() {
	for {
		h.mu.Lock()

		kept, send := h.kept, h.send

		h.kept = nil

		if len(kept) == 0 || send == nil {
			h.keeping = false
			h.mu.Unlock()

			return
		}

		h.mu.Unlock()

		for _, told := range kept {
			send(told)
		}
	}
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

// tell hands a change to the attached TUI, keeps it while the first TUI has not run yet, or
// drops it while none is attached.
//
// Parameters:
//   - told: the change.
func (h *Hub) tell(told Change) {
	h.mu.Lock()

	if h.keeping {
		h.kept = keep(h.kept, told)
		h.mu.Unlock()

		return
	}

	send := h.send
	h.mu.Unlock()

	if send != nil {
		send(told)
	}
}

// keep adds a change to the kept ones, in place of a kept change it makes stale: one of the same
// kind, or of the same source for a search change. A scan that changed the index stays changed
// when a later scan did not.
//
// Parameters:
//   - kept: the changes kept so far.
//   - newest: the newest change.
//
// Returns:
//   - []Change: the kept changes.
func keep(kept []Change, newest Change) []Change {
	for i := range kept {
		if kept[i].Kind != newest.Kind || kept[i].Key != newest.Key {
			continue
		}

		if newest.Kind == KindScanned {
			newest.Changed = newest.Changed || kept[i].Changed
		}

		kept[i] = newest

		return kept
	}

	return append(kept, newest)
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
