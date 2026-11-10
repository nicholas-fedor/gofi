// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Follower is a frontend's copy of the sources the source registry lists, the local files first
// and then the servers by name. Over the registry's listing, it keeps what the frontend itself
// learns:
//   - each source's status from the calls made for it.
//   - the counts its listings told.
//   - whether a search of every source asks the music folders, which search.local decides.
//
// Each frontend keeps its own Follower and takes each listing when its own loop gets to it, so
// a status it learns shows in the same update. A Follower holds no lock, so only one goroutine,
// such as the TUI's update loop, may use it.
type Follower struct {
	// counts holds how many albums, artists, tracks and playlists each source lists, by key and
	// kind, once a listing of that kind has told.
	counts map[sourceCount]int
	// builds counts the registry's puts of each source the follower took a listing of, by key.
	builds map[string]uint64
	// own is gofi's own playlists, which the Playlists view lists first, or nil without them. It
	// is no source of the sidebar, the search or the views that list albums.
	own *source.Connection
	// list holds the sources, the local files first and then the servers by name.
	list []source.Connection
}

// ownName is what the Playlists view's source picker and source menu call gofi's own playlists,
// which no board shows.
const ownName = source.PlaylistsKey

// NewFollower returns a follower of the sources, with nothing learned of them yet.
//
// Parameters:
//   - list: the sources in display order, which the follower copies.
//
// Returns:
//   - *Follower: the follower.
func NewFollower(list []source.Connection) *Follower {
	return &Follower{counts: map[sourceCount]int{}, builds: map[string]uint64{}, own: nil, list: slices.Clone(list)}
}

// Add puts a server the user added among the sources, after the local files and among the other
// servers by name, as [source.Compare] orders them.
//
// Parameters:
//   - src: the server. A key the follower already holds changes nothing.
func (f *Follower) Add(src *source.Connection) {
	if slices.ContainsFunc(f.list, func(each source.Connection) bool { return each.Key == src.Key }) {
		return
	}

	f.list = slices.Insert(f.list, f.place(src), *src)
}

// All returns every source, in display order.
//
// Returns:
//   - []source.Connection: the sources, in a new slice.
func (f *Follower) All() []source.Connection {
	return slices.Clone(f.list)
}

// ArtFetcher returns the source with a key when it fetches album covers.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.ArtFetcher: the source, or nil for a source the follower does not hold, such as
//     internet radio, or one that fetches no covers.
//
//nolint:ireturn // The connection holds its fetcher as the interface.
func (f *Follower) ArtFetcher(key string) source.ArtFetcher {
	src, ok := f.ByKey(key)
	if !ok {
		return nil
	}

	return src.Art
}

// Availability reports how much of a track its source lets gofi play: unavailable for a track
// the source found cannot play, and what a source that keeps such tracks in its listings says of
// it otherwise. It asks the source, which sends no request.
//
// Parameters:
//   - key: the track's source.
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: [catalog.Available] for a track not known to be held back.
func (f *Follower) Availability(key, ref string) catalog.Availability {
	src, ok := f.ByKey(key)

	switch {
	case !ok:
		return catalog.Available
	case src.Warm != nil && src.Warm.Unavailable(ref):
		return catalog.Unavailable
	case src.Avail != nil:
		return src.Avail.Availability(ref)
	default:
		return catalog.Available
	}
}

// ByKey returns the source with key, such as the source a search result comes from.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - source.Connection: the source.
//   - bool: false when the follower holds no source with key.
func (f *Follower) ByKey(key string) (source.Connection, bool) {
	index := slices.IndexFunc(f.list, func(src source.Connection) bool { return src.Key == key })
	if index < 0 {
		return source.Connection{}, false
	}

	return f.list[index], true
}

// Drop removes the source with key, as when the user removes a server, and forgets its counts.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//
// Returns:
//   - bool: whether the follower held the source.
func (f *Follower) Drop(key string) bool {
	index := slices.IndexFunc(f.list, func(src source.Connection) bool { return src.Key == key })
	if index < 0 {
		return false
	}

	f.list = slices.Delete(f.list, index, index+1)
	f.Forget(key)

	return true
}

// MarkInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//   - on: whether the source is in search.
func (f *Follower) MarkInSearch(key string, on bool) {
	index := slices.IndexFunc(f.list, func(src source.Connection) bool { return src.Key == key })
	if index >= 0 {
		f.list[index].InSearch = on
	}
}

// NewSignIns returns the servers that need signing in to and did not before, such as one whose
// token was refused.
//
// Parameters:
//   - before: the sources as they were listed before, or nil to return every server that needs
//     signing in to.
//
// Returns:
//   - []source.Connection: the servers, in display order.
func (f *Follower) NewSignIns(before []Choice) []source.Connection {
	was := make(map[string]source.Status, len(before))
	for _, entry := range before {
		was[entry.Key] = entry.Status
	}

	signIns := make([]source.Connection, 0, len(f.list))

	for i := range f.list {
		if f.list[i].Status == source.StatusSignIn && was[f.list[i].Key] != source.StatusSignIn {
			signIns = append(signIns, f.list[i])
		}
	}

	return signIns
}

// Own takes gofi's own lists, which the Playlists view lists first as one source. It lists
// playlists alone, is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil while gofi keeps none.
func (f *Follower) Own(lists source.PlaylistBrowser) {
	f.own = ownSource(lists)
}

// PlaylistSources returns the sources the Playlists view lists, in the order of its source menu.
// gofi's own playlists come first. The servers come next by name, which list albums as well. Last
// come the sources that keep playlists alone, the YouTube and SoundCloud accounts, by name. The
// local files keep no playlists and are left out.
//
// Returns:
//   - []source.Connection: the sources, in a new slice.
func (f *Follower) PlaylistSources() []source.Connection {
	listed := make([]source.Connection, 0, len(f.list)+1)
	if f.own != nil {
		listed = append(listed, *f.own)
	}

	for _, alone := range []bool{false, true} {
		for i := range f.list {
			if f.list[i].Lists != nil && f.list[i].PlaylistsOnly == alone {
				listed = append(listed, f.list[i])
			}
		}
	}

	return listed
}

// RefreshKey drops what the browser of the source with key keeps, when it keeps anything. Its
// listings are then asked for again.
//
// Parameters:
//   - key: the key of the source.
func (f *Follower) RefreshKey(key string) {
	src, ok := f.ByKey(key)
	if !ok {
		return
	}

	if src.Refresh != nil {
		src.Refresh()
	}
}

// Replace puts a server the user signed in to again or edited in place of its old connection.
// It keeps its place, or moves among the other servers by name when its name changed. Its counts
// and status start over.
//
// Parameters:
//   - src: the server. A key the follower does not hold changes nothing.
//
// Returns:
//   - bool: whether the follower held the server.
func (f *Follower) Replace(src *source.Connection) bool {
	index := slices.IndexFunc(f.list, func(each source.Connection) bool { return each.Key == src.Key })
	if index < 0 {
		return false
	}

	renamed := f.list[index].Name != src.Name

	f.list[index] = *src
	f.Forget(src.Key)

	if renamed {
		f.list = slices.Delete(f.list, index, index+1)
		f.list = slices.Insert(f.list, f.place(src), *src)
	}

	return true
}

// Report sets the status of a source from the outcome of a call made for it. The outcome of a
// canceled call says nothing about the source and is dropped.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//   - err: the call's error, or nil.
func (f *Follower) Report(key string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}

	for i := range f.list {
		if f.list[i].Key == key {
			f.list[i].Status = source.StatusOf(err)

			return
		}
	}
}

// Take lists the sources as the registry lists them now. A source added, edited, renamed or removed
// anywhere, such as through gofi source on the running gofi, shows at once. A source keeps the
// status its calls told while the registry has not built it again. The music folders keep their
// place in search. A source built again, or removed, forgets its counts.
//
// Parameters:
//   - listing: what the registry lists.
func (f *Follower) Take(listing *source.Listing) {
	list := slices.Clone(listing.Sources)

	for i := range list {
		f.keep(&list[i], listing.Builds[list[i].Key])
	}

	for i := range f.list {
		if _, listed := listing.Builds[f.list[i].Key]; !listed {
			f.Forget(f.list[i].Key)
		}
	}

	f.list, f.builds = list, maps.Clone(listing.Builds)
}

// Warmer returns the source with a key when it warms its items and knows which cannot play.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Warmer: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The connection holds its warmer as the interface.
func (f *Follower) Warmer(key string) (source.Warmer, bool) {
	src, ok := f.ByKey(key)
	if !ok || src.Warm == nil {
		return nil, false
	}

	return src.Warm, true
}

// keep carries what the follower knows of a source over to its new listing: the status its calls
// told while the registry has not built it again, and the music folders' place in search. A
// source the registry built again since the follower's last listing forgets its counts.
//
// Parameters:
//   - src: the source as the registry lists it now, which keep changes in place.
//   - build: how many times the registry put it.
func (f *Follower) keep(src *source.Connection, build uint64) {
	held, ok := f.ByKey(src.Key)
	if !ok {
		return
	}

	if src.Key == source.LocalKey {
		src.InSearch = held.InSearch
	}

	known, seen := f.builds[src.Key]

	switch {
	case !seen || known == build:
		src.Status = held.Status
	default:
		f.Forget(src.Key)
	}
}

// place returns where a server goes among the sources: before the first source it sorts ahead
// of, as [source.Compare] orders them, so after the local files and among the other servers by
// name.
//
// Parameters:
//   - src: the server, which the follower does not hold.
//
// Returns:
//   - int: the position.
func (f *Follower) place(src *source.Connection) int {
	for i := range f.list {
		if source.Compare(*src, f.list[i]) < 0 {
			return i
		}
	}

	return len(f.list)
}

// ownSource returns the source of gofi's own playlists, which the Playlists view lists first. It
// lists playlists alone, as lists lists them. It is always there, and has no covers.
//
// Parameters:
//   - lists: gofi's own lists, or nil for none.
//
// Returns:
//   - *source.Connection: the source, or nil without playlists.
func ownSource(lists source.PlaylistBrowser) *source.Connection {
	if lists == nil {
		return nil
	}

	return &source.Connection{
		Browser: nil, Lists: lists, Searcher: nil, Link: nil, Art: nil, Artists: nil, Tracks: nil,
		Open: nil, Seek: nil, Warm: nil, Report: nil, Live: false, Avail: nil, Refresh: nil, Test: nil, Err: nil,
		Key: source.PlaylistsKey, Name: ownName, Kind: source.PlaylistsKey, Label: "", Host: "", Sorts: nil,
		Status: source.StatusConnected, InSearch: false, PlaylistsOnly: true,
	}
}
