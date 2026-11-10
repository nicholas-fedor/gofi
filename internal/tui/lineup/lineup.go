// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

// Lineup holds which of the TUI's sources is active and the generation of the requests made for
// it, over the [sourcelist.Follower] that holds the sources. A source switch or a refresh starts
// a new generation, which cancels the requests of the one before it. Answers that come back for
// an old generation are stale.
//
// A Lineup holds no lock, so only the update loop may use it. Work that runs outside the
// loop takes the generation's context and number with it, and hands its outcome back to the
// loop as a message.
type Lineup struct {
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

// New returns the lineup of sources, with the first one active and its first generation
// started.
//
// Parameters:
//   - ctx: the context every generation derives from. Canceling it ends them all.
//   - follower: the sources in display order. The lineup changes their order only through its
//     own Add, Take, Replace and Drop, which keep the active source active.
//
// Returns:
//   - *Lineup: the lineup.
func New(ctx context.Context, follower *sourcelist.Follower) *Lineup {
	genCtx, cancel := context.WithCancel(ctx)

	return &Lineup{parent: ctx, ctx: genCtx, cancel: cancel, follower: follower, index: 0, gen: 1}
}

// Activate makes the source with key active and starts a new generation, even when that source
// is active already, so a new listing of it, such as one artist's albums, cancels the requests
// of the listing before it.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: false, changing nothing, when the lineup holds no source with key.
func (s *Lineup) Activate(key string) bool {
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
//   - bool: false when the lineup holds no source.
func (s *Lineup) Active() (source.Connection, bool) {
	all := s.follower.All()
	if len(all) == 0 {
		return source.Connection{}, false
	}

	return all[s.index], true
}

// Bump starts a new generation and cancels the requests of the current one.
func (s *Lineup) Bump() {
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
//     playlists alone, or a key the lineup does not hold, changes nothing.
func (s *Lineup) Choose(key string) bool {
	all := s.follower.All()

	index := slices.IndexFunc(all, func(src source.Connection) bool { return src.Key == key })
	if index < 0 || index == s.index || all[index].PlaylistsOnly {
		return false
	}

	s.index = index
	s.Bump()

	return true
}

// Generation returns the current Generation, for the requests made for the active source.
//
// Returns:
//   - [context.Context]: bounds the Generation's requests. It ends at the next bump.
//   - uint64: the Generation, which answers carry so stale ones can be dropped.
func (s *Lineup) Generation() (context.Context, uint64) {
	return s.ctx, s.gen
}

// Next makes the source after the active one active, wrapping around to the first and passing
// over the sources that keep playlists alone. It starts a new generation when the active source
// changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *Lineup) Next() bool {
	return s.Step(1)
}

// Noted sets the status of a source from the outcome of a call made for it outside the lineup's
// generations, as the lineup's current generation reports it. The outcome of a canceled call says
// nothing about the source and is dropped. So is one for gofi's own playlists, which are always
// there.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *Lineup) Noted(key string, err error) {
	s.Report(s.gen, key, err)
}

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the Participants, in a new slice.
func (s *Lineup) Participants() []search.Participant {
	list := s.follower.All()
	all := make([]search.Participant, 0, len(list))

	for i := range list {
		src := &list[i]

		all = append(all, search.Participant{
			Searcher: src.Searcher, Key: src.Key, Name: src.Name, InSearch: src.InSearch,
		})
	}

	return all
}

// Refresh drops what the active source's browser keeps, when it keeps anything, and starts a
// new generation, so the listing is asked for again.
func (s *Lineup) Refresh() {
	src, ok := s.Active()
	if ok && src.Refresh != nil {
		src.Refresh()
	}

	s.Bump()
}

// Report sets the status of a source from the outcome of a call made for it, as
// [sourcelist.Follower.Report] does. The outcome of a call from an old generation says nothing
// about the source and is dropped.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *Lineup) Report(gen uint64, key string, err error) {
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
func (s *Lineup) Step(by int) bool {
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

// activeKey returns the key of the active source.
//
// Returns:
//   - string: the key, or "" when the lineup holds no source.
func (s *Lineup) activeKey() string {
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
//   - int: the position, or -1 when the lineup holds no source with key.
func (s *Lineup) indexOf(key string) int {
	return slices.IndexFunc(s.follower.All(), func(src source.Connection) bool { return src.Key == key })
}

// previous makes the source before the active one active, wrapping around to the last and
// passing over the sources that keep playlists alone. It starts a new generation when the active
// source changes.
//
// Returns:
//   - bool: whether the active source changed, which needs two sources or more that list albums.
func (s *Lineup) previous() bool {
	return s.Step(-1)
}
