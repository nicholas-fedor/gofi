// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"context"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Bus hands the changes made outside the TUI to each TUI that subscribes. Publishing never waits,
// and a Bus is safe for concurrent use.
//
// A subscription that is read slower than changes are published has only the latest change of each
// kind pending. For a search change and for a new copy of a server's listings, that is the latest
// of each source. That bounds what a subscription has pending, for as long as nothing reads it.
//
// Each new subscription starts with how far a running scan has come and how the music folders are
// watched.
type Bus struct {
	// subs are the subscriptions, each with the changes it has not taken yet.
	subs map[*subscription]struct{}
	// held is the latest scan progress and watch status, which each new subscription starts with.
	held []Change
	// mu guards subs, held, and each subscription's pending changes.
	mu sync.Mutex
}

// subscription is one subscriber's place on the bus.
type subscription struct {
	// wake tells the subscription's goroutine that a change is pending, buffering one signal so
	// that a publish never waits.
	wake chan struct{}
	// pending are the changes the subscriber has not taken yet, which is the latest of each kind.
	pending []Change
}

// Kind is what changed.
type Kind int

// Change is one change made outside the TUI, whose Kind says which of its fields are set.
type Change struct {
	// Key is the source a command put in search or took out, for [KindSearch], or the source whose
	// listings changed, for [KindMirrored].
	Key string
	// Scrobble is how scrobbling stands, for [KindScrobble].
	Scrobble scrobble.Report
	// Watch is how the running gofi follows changes in the music folders, for [KindWatch].
	Watch source.WatchStatus
	// Kind is what changed.
	Kind Kind
	// Percent is how far a whole scan of the music folders has come, from 0 to 100, for
	// [KindProgress].
	Percent int
	// Running reports whether the scan runs, for [KindProgress]. The last change of a scan says it
	// ended.
	Running bool
	// Changed reports whether the scan added, changed, or removed a track, for [KindScanned].
	Changed bool
	// On reports whether a search of every source includes the source, for [KindSearch].
	On bool
}

// The kinds of change.
const (
	// KindFavorites is a gofi favorite command changing the favorites.
	KindFavorites Kind = iota + 1
	// KindHistory is a play recorded, or a gofi history command changing the plays.
	KindHistory
	// KindPlaylists is a gofi playlist command changing gofi's own playlists.
	KindPlaylists
	// KindStations is a gofi radio command changing the stations.
	KindStations
	// KindProgress is how far a whole scan of the music folders has come.
	KindProgress
	// KindScanned is a scan of the music folders ending.
	KindScanned
	// KindSearch is a gofi source command putting a source in search or taking it out.
	KindSearch
	// KindWatch is how the running gofi follows changes in the music folders.
	KindWatch
	// KindScrobble is how scrobbling stands.
	KindScrobble
	// KindMirrored is gofi's copy of a music server's listings holding other rows than before.
	KindMirrored
	// KindArticles is the names sorting without other articles than before.
	KindArticles
)

// NewBus returns a bus with no subscription.
//
// Returns:
//   - *Bus: the bus.
func NewBus() *Bus {
	return &Bus{subs: map[*subscription]struct{}{}, held: nil, mu: sync.Mutex{}}
}

// ArticlesChanged tells that names sort without other articles than before.
func (b *Bus) ArticlesChanged() {
	b.publish(change(KindArticles))
}

// FavoritesChanged tells that a command changed the favorites.
func (b *Bus) FavoritesChanged() {
	b.publish(change(KindFavorites))
}

// HistoryChanged tells that a play was recorded or a command changed the plays.
func (b *Bus) HistoryChanged() {
	b.publish(change(KindHistory))
}

// Mirrored tells that gofi's copy of a music server's listings holds other rows than before.
//
// Parameters:
//   - key: the server's source key.
func (b *Bus) Mirrored(key string) {
	mirrored := change(KindMirrored)

	mirrored.Key = key

	b.publish(mirrored)
}

// PlaylistsChanged tells that a command changed gofi's own playlists.
func (b *Bus) PlaylistsChanged() {
	b.publish(change(KindPlaylists))
}

// ScanProgress tells how far a whole scan of the music folders has come.
//
// Parameters:
//   - percent: how far the scan has come, from 0 to 100.
//   - running: whether the scan runs. The last call of a scan says it ended.
func (b *Bus) ScanProgress(percent int, running bool) {
	progress := change(KindProgress)

	progress.Percent, progress.Running = percent, running

	b.publish(progress)
}

// Scanned tells that a scan of the music folders ended.
//
// Parameters:
//   - changed: whether the scan added, changed, or removed a track.
func (b *Bus) Scanned(changed bool) {
	scanned := change(KindScanned)

	scanned.Changed = changed

	b.publish(scanned)
}

// ScrobbleReport tells how scrobbling stands.
//
// Parameters:
//   - report: the scrobbler's report.
func (b *Bus) ScrobbleReport(report scrobble.Report) {
	reported := change(KindScrobble)

	reported.Scrobble = report

	b.publish(reported)
}

// SearchChanged tells that a command put a source in search or took it out.
//
// Parameters:
//   - key: the source's key.
//   - on: whether a search of every source includes it.
func (b *Bus) SearchChanged(key string, on bool) {
	search := change(KindSearch)

	search.Key, search.On = key, on

	b.publish(search)
}

// StationsChanged tells that a command changed the stations.
func (b *Bus) StationsChanged() {
	b.publish(change(KindStations))
}

// Subscribe follows the bus until the context ends and then closes the channel.
//
// The channel first delivers how far a running scan has come, how the music folders are watched,
// and how scrobbling stands, when the bus was told. Then it delivers each change published after
// the call, in order. While the subscriber takes changes slower than they are published, it
// delivers only the latest change of each kind.
//
// Parameters:
//   - ctx: the lifetime of the subscription.
//
// Returns:
//   - <-chan Change: the changes, unbuffered.
func (b *Bus) Subscribe(ctx context.Context) <-chan Change {
	out := make(chan Change)
	sub := &subscription{wake: make(chan struct{}, 1), pending: nil}

	b.mu.Lock()

	sub.pending = slices.Clone(b.held)
	b.subs[sub] = struct{}{}

	if len(sub.pending) > 0 {
		sub.wake <- struct{}{}
	}

	b.mu.Unlock()

	go func() {
		defer close(out)
		defer b.leave(sub)

		for {
			select {
			case <-ctx.Done():
				return
			case <-sub.wake:
			}

			for next, ok := b.take(sub); ok; next, ok = b.take(sub) {
				select {
				case <-ctx.Done():
					return
				case out <- next:
				}
			}
		}
	}()

	return out
}

// WatchStatus tells how the running gofi follows changes in the music folders.
//
// Parameters:
//   - status: how the folders are watched.
func (b *Bus) WatchStatus(status source.WatchStatus) {
	watched := change(KindWatch)

	watched.Watch = status

	b.publish(watched)
}

// leave drops a subscription whose subscriber has gone.
//
// Parameters:
//   - sub: the subscription.
func (b *Bus) leave(sub *subscription) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.subs, sub)
}

// publish hands a change to each subscription without waiting for any.
//
// A subscription that has not taken the last change of the same kind gets this one in its place.
// For a search change, that is the last change of the same source. Scan progress, watch status, and
// how scrobbling stands are also held for the next subscriptions.
//
// Parameters:
//   - told: the change.
func (b *Bus) publish(told Change) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if told.Kind == KindProgress || told.Kind == KindWatch || told.Kind == KindScrobble {
		b.held = merge(b.held, told)
	}

	for sub := range b.subs {
		sub.pending = merge(sub.pending, told)

		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

// take takes the oldest change a subscription has not taken yet.
//
// Parameters:
//   - sub: the subscription.
//
// Returns:
//   - Change: the change.
//   - bool: false when none is pending.
func (b *Bus) take(sub *subscription) (Change, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(sub.pending) == 0 {
		return change(0), false
	}

	next := sub.pending[0]

	sub.pending = slices.Delete(sub.pending, 0, 1)

	return next, true
}

// merge adds a change to the changes not taken yet, in place of one it makes stale.
//
// That is one of the same kind, or of the same source for a search change. A scan change still
// reports a changed index when it replaces one that did, even if the later scan changed nothing.
//
// Parameters:
//   - pending: the changes not taken yet.
//   - newest: the newest change.
//
// Returns:
//   - []Change: the changes not taken yet.
func merge(pending []Change, newest Change) []Change {
	for i := range pending {
		if pending[i].Kind != newest.Kind || pending[i].Key != newest.Key {
			continue
		}

		if newest.Kind == KindScanned {
			newest.Changed = newest.Changed || pending[i].Changed
		}

		pending[i] = newest

		return pending
	}

	return append(pending, newest)
}

// change returns a change of a kind, with no value in its other fields.
//
// Parameters:
//   - kind: what changed.
//
// Returns:
//   - Change: the change.
func change(kind Kind) Change {
	return Change{
		Watch: source.WatchStatus{}, Scrobble: scrobble.Report{Stream: "", Services: nil, Entry: 0}, Key: "",
		Kind: kind, Percent: 0, Running: false, Changed: false, On: false,
	}
}
