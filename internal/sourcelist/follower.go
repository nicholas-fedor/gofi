// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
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

// Follower is a frontend's copy of the sources the source registry lists, the local files first and
// the servers by name. Over the registry's listing, it keeps what the frontend itself learns:
//   - each source's status from the calls made for it.
//   - the counts its listings told.
//   - whether a search of every source includes the music folders, which search.local decides.
//
// Each frontend has a Follower of its own and takes each listing when its loop gets to it. A status
// the frontend learns then shows in the same update. A Follower has no lock, so only one goroutine,
// such as the TUI's update loop, may use it.
type Follower struct {
	// counts holds how many albums, artists, tracks, and playlists each source lists, by key and
	// kind, once a listing of that kind has told.
	counts map[sourceCount]int
	// builds holds the registry's number of each source's build in the listing the follower took, by key.
	builds map[string]uint64
	// checked holds the build of each server handed out to be checked, by key.
	checked map[string]uint64
	// art fetches the covers of the sources the lists leave out, such as internet radio's, by key.
	art map[string]source.ArtFetcher
	// own is gofi's own playlists, or nil without them. The Playlists view lists them first, but
	// they are no source of the sidebar, the search, or the views that list albums.
	own *source.Connection
	// list holds the sources, the local files first and the servers by name.
	list []source.Connection
}

// NewFollower returns a follower of the sources, with nothing learned of them yet.
//
// Parameters:
//   - list: the sources in display order, which the follower copies.
//
// Returns:
//   - *Follower: the follower.
func NewFollower(list []source.Connection) *Follower {
	return &Follower{
		counts: map[sourceCount]int{}, builds: map[string]uint64{}, checked: map[string]uint64{},
		art: map[string]source.ArtFetcher{}, own: nil, list: slices.Clone(list),
	}
}

// Add puts a server the user added among the sources, after the local files and among the other
// servers by name.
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

// ArtFetcher returns what fetches the covers of the source with a key, and the origin those covers are kept
// by. For a source the lists leave out, that is the fetcher [Follower.KeepArt] keeps.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.ArtFetcher: the fetcher, or nil for a source the follower does not know or one that
//     fetches no covers.
//   - source.Origin: the origin, at revision 0 for a source the lists leave out.
//
//nolint:ireturn // The connection holds its fetcher as the interface.
func (f *Follower) ArtFetcher(key string) (source.ArtFetcher, source.Origin) {
	src, ok := f.ByKey(key)
	if !ok {
		return f.art[key], source.Origin{Key: key, Revision: 0}
	}

	return src.Art, src.Origin()
}

// Availability reports how much of a track its source lets gofi play. A track the source found
// cannot play is unavailable. A source that keeps such tracks in its listings says how much of each
// one plays. The answer comes from the source, which sends no request.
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
//   - bool: false when the follower has no source with that key.
func (f *Follower) ByKey(key string) (source.Connection, bool) {
	index := f.IndexOf(key)
	if index < 0 {
		return source.Connection{}, false
	}

	return f.list[index], true
}

// Drop removes the source with key, such as when the user removes a server, and forgets its counts.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//
// Returns:
//   - bool: whether the follower had the source.
func (f *Follower) Drop(key string) bool {
	index := f.IndexOf(key)
	if index < 0 {
		return false
	}

	f.list = slices.Delete(f.list, index, index+1)
	f.forget(key)

	return true
}

// IndexOf returns where the source with key sits in display order.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the position, or -1 when the follower has no source with that key.
func (f *Follower) IndexOf(key string) int {
	return slices.IndexFunc(f.list, func(src source.Connection) bool { return src.Key == key })
}

// KeepArt keeps what fetches the covers of a source the lists leave out, such as podcasts or internet
// radio.
//
// Parameters:
//   - key: the source's key.
//   - art: the fetcher, or nil for none.
func (f *Follower) KeepArt(key string, art source.ArtFetcher) {
	if art == nil {
		delete(f.art, key)

		return
	}

	f.art[key] = art
}

// MarkInSearch records whether a search of every source includes the source with a key.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//   - on: whether the source is in search.
func (f *Follower) MarkInSearch(key string, on bool) {
	index := f.IndexOf(key)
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

// Replace puts a server the user signed in to again or edited in place of its old connection. It
// keeps its place, or moves among the other servers by name when its name changed, and its counts
// and status start over.
//
// Parameters:
//   - src: the server. A key the follower does not hold changes nothing.
//
// Returns:
//   - bool: whether the follower had the server.
func (f *Follower) Replace(src *source.Connection) bool {
	index := f.IndexOf(src.Key)
	if index < 0 {
		return false
	}

	renamed := f.list[index].Name != src.Name

	f.list[index] = *src
	f.forget(src.Key)

	if renamed {
		f.list = slices.Delete(f.list, index, index+1)
		f.list = slices.Insert(f.list, f.place(src), *src)
	}

	return true
}

// Report sets the status of a source once a call made for it ended. The outcome of a canceled call
// says nothing about the source and is dropped.
//
// A source with a service has the status its last call to the service gave. The call reported may be a
// listing from memory, which succeeds while the service is down.
//
// Parameters:
//   - key: the key of the source. A key the follower does not hold changes nothing.
//   - err: the call's error, or nil.
func (f *Follower) Report(key string, err error) {
	index := f.IndexOf(key)
	if index < 0 || errors.Is(err, context.Canceled) {
		return
	}

	src, status := &f.list[index], source.StatusOf(err)
	if src.ServiceStatus != nil {
		status = src.ServiceStatus()
	}

	if status != source.StatusUnchecked {
		src.Status = status
	}
}

// Take lists the sources as the registry lists them now.
//
// A source added, edited, renamed, or removed anywhere, such as through gofi source on the running
// gofi, shows at once. A source keeps the status its calls told while the registry has not built it
// again. The music folders keep their place in search. A source built again, or removed, forgets
// its counts.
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
			f.forget(f.list[i].Key)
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

// keep carries what the follower knows of a source over to its new listing. That is the status its
// calls told, while the registry has not built it again, and the music folders' place in search.
//
// A source the registry built again since the follower's last listing forgets its counts.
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
		f.forget(src.Key)
	}
}

// place returns where a server goes among the sources, after the local files and among the other
// servers by name.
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

// ApplyLocalSearch puts the music folders in search or leaves them out of it, in a list of sources,
// without changing any server's place in search.
//
// Parameters:
//   - listed: the sources, which change in place.
//   - on: whether a search of every source includes the music folders.
func ApplyLocalSearch(listed []source.Connection, on bool) {
	for i := range listed {
		if listed[i].Key == source.LocalKey {
			listed[i].InSearch = on
		}
	}
}

// UnlistedStatus returns the status of a source the sidebar does not list, such as internet radio.
//
// Parameters:
//   - key: the source name.
//
// Returns:
//   - source.Status: [source.StatusConnected] for internet radio, whose stations play, and
//     [source.StatusUnchecked] for any other source.
func UnlistedStatus(key string) source.Status {
	if key == source.RadioKey {
		return source.StatusConnected
	}

	return source.StatusUnchecked
}
