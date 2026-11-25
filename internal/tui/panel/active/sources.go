// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Sources holds which of the TUI's sources is active and the generation of the requests made for
// it, over the [sourcelist.Follower] that holds the sources. A source switch or a refresh starts
// a new generation, which cancels the requests of the one before it. Answers that come back for
// an old generation are stale.
//
// Sources holds no lock, so only the update loop may use it. Work that runs outside the
// loop takes the generation's context and number with it, and hands its outcome back to the
// loop as a message.
type Sources struct {
	// parent is the context every generation's context derives from, such as the TUI's root
	// context.
	parent context.Context //nolint:containedctx // Every generation derives from the TUI's own lifetime.
	// ctx bounds the requests of the current generation.
	ctx context.Context //nolint:containedctx // A generation's requests stop together when the next one starts.
	// cancel ends ctx.
	cancel context.CancelFunc
	// follower holds the sources, in display order, and what the TUI learns of each.
	follower *sourcelist.Follower
	// index is the position of the active source in the follower's list.
	index int
	// gen counts the generations, starting at 1.
	gen uint64
}

// NewSources returns the sources, with the first one active and its first generation
// started.
//
// Parameters:
//   - ctx: the context every generation derives from. Canceling it ends them all.
//   - follower: the sources in display order. Sources changes their order only through its
//     own Add, Take, Replace and Drop, which keep the active source active.
//
// Returns:
//   - *Sources: the sources.
func NewSources(ctx context.Context, follower *sourcelist.Follower) *Sources {
	genCtx, cancel := context.WithCancel(ctx)

	return &Sources{parent: ctx, ctx: genCtx, cancel: cancel, follower: follower, index: 0, gen: 1}
}

// Activate makes the source with key active and starts a new generation, even when that source
// is active already, so a new listing of it, such as one artist's albums, cancels the requests
// of the listing before it.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: false, changing nothing, when no listed source has key.
func (s *Sources) Activate(key string) bool {
	index := s.indexOf(key)
	if index < 0 {
		return false
	}

	s.index = index
	s.Bump()

	return true
}

// Active returns the Active source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when no source is listed.
func (s *Sources) Active() (source.Connection, bool) {
	all := s.follower.All()
	if len(all) == 0 {
		return source.Connection{}, false
	}

	return all[s.index], true
}

// Add puts a server the user added among the sources, as [sourcelist.Follower.Add] does. The
// active source stays active.
//
// Parameters:
//   - src: the server. A key already listed changes nothing.
func (s *Sources) Add(src *source.Connection) {
	activeKey := s.activeKey()

	s.follower.Add(src)

	s.index = max(s.indexOf(activeKey), 0)
}

// Bump starts a new generation and cancels the requests of the current one.
func (s *Sources) Bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.parent)
	s.gen++
}

// Choose makes the source with key active, when it lists albums. It starts a new generation when
// the active source changes.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed. Choosing the active source, a source that keeps
//     playlists alone, or an unlisted key, changes nothing.
func (s *Sources) Choose(key string) bool {
	all := s.follower.All()

	index := slices.IndexFunc(all, func(src source.Connection) bool { return src.Key == key })
	if index < 0 || index == s.index || all[index].PlaylistsOnly {
		return false
	}

	s.index = index
	s.Bump()

	return true
}

// Drop removes the source with key, as when the user removes a server. When the source was
// active, the first source becomes active and a new generation starts, which cancels the requests
// made for the removed one.
//
// Parameters:
//   - key: the key of the source. An unlisted key changes nothing.
//
// Returns:
//   - bool: whether the active source changed.
func (s *Sources) Drop(key string) bool {
	activeKey := s.activeKey()

	if !s.follower.Drop(key) {
		return false
	}

	if key == activeKey {
		s.index = 0
		s.Bump()

		return true
	}

	s.index = max(s.indexOf(activeKey), 0)

	return false
}

// FollowLocalSearch puts the music folders in search or leaves them out as search.local says after
// a change of the settings.
//
// The search asks the new members from its next query, as after the Sources view's i, and the
// Local card shows the change. Music folders already in search that way stay as they are. That
// happens after i or gofi source search local, which also deliver the change.
//
// Parameters:
//   - msg: whether a search of every source asks the music folders.
func (s *Sources) FollowLocalSearch(msg *ask.LocalSearchMsg) {
	src, ok := s.follower.ByKey(source.LocalKey)
	if !ok || src.InSearch == msg.On {
		return
	}

	s.follower.MarkInSearch(source.LocalKey, msg.On)
}

// Generation returns the current Generation, for the requests made for the active source.
//
// Returns:
//   - [context.Context]: bounds the Generation's requests. It ends at the next bump.
//   - uint64: the Generation, which answers carry so stale ones can be dropped.
func (s *Sources) Generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// Next makes the source after the active one active, wrapping around to the first and passing
// over the sources that keep playlists alone. It starts a new generation when the active source
// changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *Sources) Next() bool {
	return s.Step(1)
}

// Noted sets the status of a source from the outcome of a call made for it outside its
// generations, as the current generation reports it. The outcome of a canceled call says
// nothing about the source and is dropped. So is one for gofi's own playlists, which are always
// there.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *Sources) Noted(key string, err error) {
	s.Report(s.gen, key, err)
}

// Refresh drops what the active source's browser keeps, when it keeps anything, and starts a
// new generation, so the listing is asked for again.
func (s *Sources) Refresh() {
	src, ok := s.Active()
	if ok && src.Refresh != nil {
		src.Refresh()
	}

	s.Bump()
}

// Replace puts a server the user signed in to again or edited in place of its old connection,
// as [sourcelist.Follower.Replace] does. The active source stays active.
//
// Parameters:
//   - src: the server. An unlisted key changes nothing.
//
// Returns:
//   - bool: whether the server is the active source.
func (s *Sources) Replace(src *source.Connection) bool {
	activeKey := s.activeKey()

	if !s.follower.Replace(src) {
		return false
	}

	s.index = max(s.indexOf(activeKey), 0)

	return src.Key == activeKey
}

// Report sets the status of a source from the outcome of a call made for it, as
// [sourcelist.Follower.Report] does. The outcome of a call from an old generation says nothing
// about the source and is dropped.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *Sources) Report(gen uint64, key string, err error) {
	if gen != s.gen {
		return
	}

	s.follower.Report(key, err)
}

// Step moves the active source by one place among the sources that list albums, wrapping around
// at either end, and starts a new generation.
//
// Parameters:
//   - by: 1 to move forward, or -1 to move back.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *Sources) Step(by int) bool {
	all := s.follower.All()
	n := len(all)

	for at, moves := s.index, 1; moves < n; moves++ {
		at = (at + by + n) % n
		if all[at].PlaylistsOnly {
			continue
		}

		s.index = at
		s.Bump()

		return true
	}

	return false
}

// Take lists the sources as the registry lists them now, as [sourcelist.Follower.Take] does. The
// active source stays active while it is listed. Otherwise the first source becomes active and a
// new generation starts.
//
// Parameters:
//   - listing: what the registry lists.
//
// Returns:
//   - bool: whether the active source changed.
func (s *Sources) Take(listing *source.Listing) bool {
	activeKey := s.activeKey()

	s.follower.Take(listing)

	index := s.indexOf(activeKey)
	if index >= 0 {
		s.index = index

		return false
	}

	s.index = 0

	if activeKey == "" && len(listing.Sources) == 0 {
		return false
	}

	s.Bump()

	return true
}

// activeKey returns the key of the active source.
//
// Returns:
//   - string: the key, or "" when no source is listed.
func (s *Sources) activeKey() string {
	if src, ok := s.Active(); ok {
		return src.Key
	}

	return ""
}

// indexOf returns where the source with key sits in display order.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the position, or -1 when no listed source has key.
func (s *Sources) indexOf(key string) int {
	return slices.IndexFunc(s.follower.All(), func(src source.Connection) bool { return src.Key == key })
}

// previous makes the source before the active one active, wrapping around to the last and
// passing over the sources that keep playlists alone. It starts a new generation when the active
// source changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *Sources) previous() bool {
	return s.Step(-1)
}
