// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ListsView is the Playlists view as the sidebar reads which source it lists.
type ListsView interface {
	// SourceKey returns the key of the source the view lists, or "" for gofi's own playlists.
	SourceKey() string
}

// Listed is every source as the sidebar lists it, with the one it marks.
//
// The sidebar shows the list, which [Listed.ListSources] takes again after every message, so a
// status or count that changes shows at once. The source menu opens on [Listed.ListedKey].
type Listed struct {
	// sources holds the sources and the active one.
	sources *Sources
	// lists is the Playlists view, whose source the sidebar marks while that view is open.
	lists ListsView
	// open returns the open tab.
	open func() view.TabNumber
	// count returns what the open view counts.
	count func() sourcelist.CountKind
	// kinds declares the label of each kind of source. The label is the name shown for a source
	// the sidebar does not list, such as one removed while its tracks are still queued. It is nil
	// to declare none.
	kinds accounts.Declarer
	// listed lists every source as the sidebar shows it, in display order, with its status and
	// its count of the kind the open view counts.
	listed []sourcelist.Choice
	// active is the position in listed of the source the sidebar marks, or -1 for gofi's own
	// playlists, which the sidebar does not list.
	active int
}

// NewListed returns the sources as the sidebar lists them, with none listed yet.
//
// Parameters:
//   - sources: the sources and the active one.
//   - lists: the Playlists view.
//   - kinds: declares the label of each kind of source, or nil to declare none.
//   - open: returns the open tab.
//   - count: returns what the open view counts.
//
// Returns:
//   - *Listed: the list, empty until [Listed.ListSources] takes it.
func NewListed(
	sources *Sources, lists ListsView, kinds accounts.Declarer, open func() view.TabNumber,
	count func() sourcelist.CountKind,
) *Listed {
	return &Listed{
		sources: sources, lists: lists, open: open, count: count, kinds: kinds, listed: nil, active: 0,
	}
}

// Choices returns every source as the sidebar lists it.
//
// Returns:
//   - []sourcelist.Choice: a copy of the list, in display order.
func (l *Listed) Choices() []sourcelist.Choice {
	return slices.Clone(l.listed)
}

// ListSources lists the sources as the follower has them now, each with its count of what the
// open view counts, and marks the source the open view lists.
func (l *Listed) ListSources() {
	key := l.ListedKey()

	l.listed = l.sources.follower.SidebarChoices(l.count())
	l.active = slices.IndexFunc(l.listed, func(entry sourcelist.Choice) bool { return entry.Key == key })
}

// ListedKey returns the key of the source the open view lists, which the sidebar marks and the
// source menu opens on: the Playlists view's source while that view is open, or else the active
// source.
//
// Returns:
//   - string: the key, or "" while there is none.
func (l *Listed) ListedKey() string {
	if l.open() == view.TabPlaylists {
		return l.lists.SourceKey()
	}

	src, _ := l.sources.Active()

	return src.Key
}

// Marked returns the position in the list of the source the sidebar marks.
//
// Returns:
//   - int: the position, or -1 for gofi's own playlists, which the sidebar does not list.
func (l *Listed) Marked() int {
	return l.active
}

// SourceName names a source as the sidebar lists it, without its host, or by its kind for a
// source the sidebar does not list, such as Podcast.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: the name.
func (l *Listed) SourceName(key string) string {
	if entry, ok := l.find(key); ok {
		return entry.Name
	}

	return accounts.SourceLabel(key, l.kinds)
}

// SourceTitle names a track's source as the sidebar lists it, with a server's host after it.
//
// A server shows as Navidrome · music.home.lan. A source the sidebar does not list shows its kind,
// such as Internet radio for a station.
//
// Parameters:
//   - key: the key of the source, such as "subsonic:3".
//
// Returns:
//   - string: the source's display name, and its host when it has one.
func (l *Listed) SourceTitle(key string) string {
	if entry, ok := l.find(key); ok {
		return format.Join(entry.Name, entry.Host)
	}

	return accounts.SourceLabel(key, l.kinds)
}

// Status returns what the last call said about a source the sidebar lists.
//
// A source the sidebar does not list shows connected for internet radio and unchecked for any
// other.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - source.Status: the status.
func (l *Listed) Status(key string) source.Status {
	if entry, ok := l.find(key); ok {
		return entry.Status
	}

	return sourcelist.UnlistedStatus(key)
}

// find returns the entry of a source the sidebar lists.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - sourcelist.Choice: the entry.
//   - bool: false when the sidebar does not list the source.
func (l *Listed) find(key string) (sourcelist.Choice, bool) {
	at := slices.IndexFunc(l.listed, func(entry sourcelist.Choice) bool { return entry.Key == key })
	if at < 0 {
		return sourcelist.Choice{}, false
	}

	return l.listed[at], true
}
