// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"context"
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
)

// Lineup holds the sources the TUI lists, as the source registry lists them. It also holds which
// one is active and the generation of the requests made for it. A source switch or a refresh starts
// a new generation, which cancels the requests of the one before it. Answers that come back for an
// old generation are stale. Over the registry's listing, the lineup keeps what the TUI itself
// learns:
//   - each source's status from the calls made for it.
//   - the counts its listings told.
//   - whether a search of every source asks the music folders, which search.local decides.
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
	// counts holds how many albums, artists, tracks and playlists each source lists, by key and
	// kind, once a listing of that kind has told.
	counts map[sourceCount]int
	// builds counts the registry's puts of each source the lineup took a listing of, by key.
	builds map[string]uint64
	// own is gofi's own playlists, which the Playlists view lists first, or nil without them. It
	// is no source of the sidebar, the search or the views that list albums.
	own *source.Connection
	// list holds the sources, the local files first and then the servers by name.
	list []source.Connection
	// index is the position of the active source in list.
	index int
	// gen counts the generations, starting at 1.
	gen uint64
}

// New returns the lineup of sources, with the first one active and its first generation
// started.
//
// Parameters:
//   - ctx: the context every generation derives from. Canceling it ends them all.
//   - list: the sources in display order, which the lineup copies.
//
// Returns:
//   - *Lineup: the lineup.
func New(ctx context.Context, list []source.Connection) *Lineup {
	genCtx, cancel := context.WithCancel(ctx)

	return &Lineup{
		parent: ctx, ctx: genCtx, cancel: cancel, counts: map[sourceCount]int{}, builds: map[string]uint64{},
		own: nil, list: slices.Clone(list), index: 0, gen: 1,
	}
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
	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == key })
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
	if len(s.list) == 0 {
		return source.Connection{}, false
	}

	return s.list[s.index], true
}

// All returns every source, in display order.
//
// Returns:
//   - []source.Connection: the sources, in a new slice.
func (s *Lineup) All() []source.Connection {
	return slices.Clone(s.list)
}

// Bump starts a new generation and cancels the requests of the current one.
func (s *Lineup) Bump() {
	s.cancel()

	//nolint:fatcontext // Every generation derives from parent, never from the one before it.
	s.ctx, s.cancel = context.WithCancel(s.parent)
	s.gen++
}

// ByKey returns the source with key, such as the source a search result comes from.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when the lineup holds no source with key.
func (s *Lineup) ByKey(key string) (source.Connection, bool) {
	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == key })
	if index < 0 {
		return source.Connection{}, false
	}

	return s.list[index], true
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
	index := slices.IndexFunc(s.list, func(src source.Connection) bool { return src.Key == key })
	if index < 0 || index == s.index || s.list[index].PlaylistsOnly {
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

// Participants returns every source as a search participant, in display order.
//
// Returns:
//   - []search.Participant: the Participants, in a new slice.
func (s *Lineup) Participants() []search.Participant {
	all := make([]search.Participant, 0, len(s.list))

	for i := range s.list {
		src := &s.list[i]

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

// Report sets the status of a source from the outcome of a call made for it. The outcome of a
// call from an old generation, or of a canceled call, says nothing about the source and is
// dropped.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (s *Lineup) Report(gen uint64, key string, err error) {
	if gen != s.gen || errors.Is(err, context.Canceled) {
		return
	}

	for i := range s.list {
		if s.list[i].Key == key {
			s.list[i].Status = source.StatusOf(err)

			return
		}
	}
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
	n := len(s.list)

	for at, moves := s.index, 1; moves < n; moves++ {
		at = (at + by + n) % n
		if s.list[at].PlaylistsOnly {
			continue
		}

		s.index = at
		s.Bump()

		return true
	}

	return false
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
