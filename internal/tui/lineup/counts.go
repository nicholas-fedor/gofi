// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	tuiview "github.com/nicholas-fedor/gofi/internal/tui/view"
)

// Kind is what a source's count counts: its albums, artists, tracks or playlists.
type Kind int

// sourceCount names one count of one source.
type sourceCount struct {
	// key is the key of the source.
	key string
	// kind is what the count counts.
	kind Kind
}

// The kinds a source's listings count.
const (
	// Albums counts the albums a source lists.
	Albums Kind = iota + 1
	// Artists counts the artists a source lists.
	Artists
	// Tracks counts the tracks a source lists.
	Tracks
	// Playlists counts the playlists a source lists.
	Playlists
)

// Tallied records how many of a kind a source lists, once a listing of them has told: a page
// reported the total, or the listing reached its end.
//
// Parameters:
//   - key: the key of the source.
//   - kind: what the listing lists.
//   - total: how many it holds.
func (s *Lineup) Tallied(key string, kind Kind, total int) {
	s.counts[sourceCount{key: key, kind: kind}] = total
}

// Tally returns how many of a kind a source lists.
//
// Parameters:
//   - key: the key of the source.
//   - kind: what to count.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *Lineup) Tally(key string, kind Kind) (int, bool) {
	n, ok := s.counts[sourceCount{key: key, kind: kind}]

	return n, ok
}

// Forget drops every count of a source, as when it is removed or connected again.
//
// Parameters:
//   - key: the key of the source.
func (s *Lineup) Forget(key string) {
	for _, kind := range []Kind{Albums, Artists, Tracks, Playlists} {
		delete(s.counts, sourceCount{key: key, kind: kind})
	}
}

// Total returns how many albums a source lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the number of albums, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (s *Lineup) Total(key string) (int, bool) {
	return s.Tally(key, Albums)
}

// PlaylistTotal returns how many playlists a source lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the number of playlists, or 0 when it is not known.
//   - bool: whether a listing of the source's playlists has told it.
func (s *Lineup) PlaylistTotal(key string) (int, bool) {
	return s.Tally(key, Playlists)
}

// SidebarChoices lists every source as the sidebar shows them, each with its count of the kind the
// open view counts as the sidebar shows it. A source that keeps playlists alone counts nothing but
// its playlists.
//
// Parameters:
//   - kind: what the open view counts.
//
// Returns:
//   - []tuiview.Choice: one entry per source, in display order.
func (s *Lineup) SidebarChoices(kind Kind) []tuiview.Choice {
	all := s.All()
	entries := make([]tuiview.Choice, 0, len(all))

	for i := range all {
		count, counted := s.sidebarCount(&all[i], kind)

		entries = append(entries, choiceOf(&all[i], func(string) (int, bool) { return count, counted }))
	}

	return entries
}

// sidebarCount returns the count the sidebar shows for a source while the open view counts kind.
// A source that keeps playlists alone, such as YouTube, counts nothing but its playlists.
//
// Parameters:
//   - src: the source.
//   - kind: what the open view counts.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether the sidebar shows a count.
func (s *Lineup) sidebarCount(src *source.Connection, kind Kind) (int, bool) {
	if src.PlaylistsOnly && kind != Playlists {
		return 0, false
	}

	return s.Tally(src.Key, kind)
}

// CountsOf returns the counts a source's listings reported, by what they count, leaving out the
// listings that reported no size.
//
// Parameters:
//   - totals: the listings' sizes.
//
// Returns:
//   - map[countKind]int: how many of each kind the source holds, for each listing that reported
//     its size.
func CountsOf(totals source.Totals) map[Kind]int {
	counts := make(map[Kind]int)

	keepTotal(counts, Albums, totals.Albums)
	keepTotal(counts, Artists, totals.Artists)
	keepTotal(counts, Tracks, totals.Tracks)

	return counts
}

// keepTotal records a listing's size in counts, unless the listing did not report it.
//
// Parameters:
//   - counts: the counts to add to.
//   - kind: what the listing lists.
//   - total: the size it reported, or [catalog.TotalUnknown].
func keepTotal(counts map[Kind]int, kind Kind, total int) {
	if total != catalog.TotalUnknown {
		counts[kind] = total
	}
}

// choiceOf returns how the sidebar and the source menu list a source.
//
// Parameters:
//   - src: the source.
//   - total: reads the count the entry shows, by the source's key.
//
// Returns:
//   - tuiview.Choice: the entry.
func choiceOf(src *source.Connection, total func(key string) (int, bool)) tuiview.Choice {
	count, counted := total(src.Key)

	return tuiview.Choice{
		Key: src.Key, Name: src.Name, Host: src.Host, Count: count, Status: src.Status, Counted: counted,
	}
}
