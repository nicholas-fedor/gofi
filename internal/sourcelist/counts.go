// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// CountKind is what a source's count counts: its albums, artists, tracks or playlists. The zero
// CountKind counts nothing.
type CountKind int

// sourceCount names one count of one source.
type sourceCount struct {
	// key is the key of the source.
	key string
	// kind is what the count counts.
	kind CountKind
}

// Choice is one source as the source menu and the sidebar list it.
type Choice struct {
	// Key is the key of the source, such as "local" or "subsonic:3".
	Key string
	// Name is the display name of the source.
	Name string
	// Host is the host name of a server, such as music.home.lan, or "" for the local files.
	Host string
	// Count is what the entry shows the source lists. In the sidebar, it is how many of the kind
	// the open view counts. In the source menu, it is how many albums, or how many playlists in
	// the Playlists view's menu. It is 0 while it is not known.
	Count int
	// Status is what the last call said about the source.
	Status source.Status
	// Counted reports whether Count is known.
	Counted bool
}

// The kinds a source's listings count.
const (
	// CountAlbums counts the albums a source lists.
	CountAlbums CountKind = iota + 1
	// CountArtists counts the artists a source lists.
	CountArtists
	// CountTracks counts the tracks a source lists.
	CountTracks
	// CountPlaylists counts the playlists a source lists.
	CountPlaylists
)

// Tallied records how many of a kind a source lists, once a listing of them has told: a page
// reported the total, or the listing reached its end.
//
// Parameters:
//   - key: the key of the source.
//   - kind: what the listing lists.
//   - total: how many it holds.
func (f *Follower) Tallied(key string, kind CountKind, total int) {
	f.counts[sourceCount{key: key, kind: kind}] = total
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
func (f *Follower) Tally(key string, kind CountKind) (int, bool) {
	n, ok := f.counts[sourceCount{key: key, kind: kind}]

	return n, ok
}

// Forget drops every count of a source, as when it is removed or connected again.
//
// Parameters:
//   - key: the key of the source.
func (f *Follower) Forget(key string) {
	for _, kind := range []CountKind{CountAlbums, CountArtists, CountTracks, CountPlaylists} {
		delete(f.counts, sourceCount{key: key, kind: kind})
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
func (f *Follower) Total(key string) (int, bool) {
	return f.Tally(key, CountAlbums)
}

// PlaylistTotal returns how many playlists a source lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the number of playlists, or 0 when it is not known.
//   - bool: whether a listing of the source's playlists has told it.
func (f *Follower) PlaylistTotal(key string) (int, bool) {
	return f.Tally(key, CountPlaylists)
}

// OwnTotal returns the count a source's own listing gives it, which its card in the Sources view
// shows. The count is how many albums it lists, or how many playlists for a source that keeps
// playlists alone, such as YouTube.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (f *Follower) OwnTotal(src *source.Connection) (int, bool) {
	if src.PlaylistsOnly {
		return f.PlaylistTotal(src.Key)
	}

	return f.Total(src.Key)
}

// SidebarChoices lists every source as the sidebar shows them, each with its count of the kind the
// open view counts as the sidebar shows it. A source that keeps playlists alone counts nothing but
// its playlists.
//
// Parameters:
//   - kind: what the open view counts.
//
// Returns:
//   - []Choice: one entry per source, in display order.
func (f *Follower) SidebarChoices(kind CountKind) []Choice {
	all := f.All()
	entries := make([]Choice, 0, len(all))

	for i := range all {
		count, counted := f.sidebarCount(&all[i], kind)

		entries = append(entries, ChoiceOf(&all[i], func(string) (int, bool) { return count, counted }))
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
func (f *Follower) sidebarCount(src *source.Connection, kind CountKind) (int, bool) {
	if src.PlaylistsOnly && kind != CountPlaylists {
		return 0, false
	}

	return f.Tally(src.Key, kind)
}

// CountsOf returns the counts a source's listings reported, by what they count, leaving out the
// listings that reported no size.
//
// Parameters:
//   - totals: the listings' sizes.
//
// Returns:
//   - map[CountKind]int: how many of each kind the source holds, for each listing that reported
//     its size.
func CountsOf(totals source.Totals) map[CountKind]int {
	counts := make(map[CountKind]int)

	keepTotal(counts, CountAlbums, totals.Albums)
	keepTotal(counts, CountArtists, totals.Artists)
	keepTotal(counts, CountTracks, totals.Tracks)

	return counts
}

// keepTotal records a listing's size in counts, unless the listing did not report it.
//
// Parameters:
//   - counts: the counts to add to.
//   - kind: what the listing lists.
//   - total: the size it reported, or [catalog.TotalUnknown].
func keepTotal(counts map[CountKind]int, kind CountKind, total int) {
	if total != catalog.TotalUnknown {
		counts[kind] = total
	}
}

// ChoiceOf returns how the sidebar and the source menu list a source.
//
// Parameters:
//   - src: the source.
//   - total: reads the count the entry shows, by the source's key.
//
// Returns:
//   - Choice: the entry.
func ChoiceOf(src *source.Connection, total func(key string) (int, bool)) Choice {
	count, counted := total(src.Key)

	return Choice{
		Key: src.Key, Name: src.Name, Host: src.Host, Count: count, Status: src.Status, Counted: counted,
	}
}
