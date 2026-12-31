// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Registry holds the sources gofi lists by key.
//
// Each has the player that plays it. It also holds the players of the sources that are not listed,
// such as the stations, by key. It is safe for concurrent use, so a source the user adds while gofi
// runs joins it beside the controller's opens. What follows the registry, such as the TUI, hears of
// each change.
type Registry struct {
	// players holds the players by key.
	players map[string]Player
	// listed holds the listed sources by key.
	listed map[string]Connection
	// builds holds the number of each listed source's last put, by key.
	builds map[string]uint64
	// followers receive the listing after each change, one slot each.
	followers []chan Listing
	// puts counts the puts of every source, which numbers each put.
	puts uint64
	// mu guards every other field.
	mu sync.RWMutex
}

// Sorting is the orders a listed source lists in.
type Sorting struct {
	// Albums are the album orders, in the sort menu's order.
	Albums []catalog.AlbumSort
	// Reversible are the album orders the source also lists the other way.
	Reversible []catalog.AlbumSort
	// Artists are the artist orders, each either way, in menu order.
	Artists []catalog.ArtistSort
	// Tracks are the track orders, each either way, in menu order.
	Tracks []catalog.TrackSort
}

// NewRegistry returns an empty registry.
//
// Returns:
//   - *Registry: the registry.
func NewRegistry() *Registry {
	return &Registry{
		players: make(map[string]Player), listed: make(map[string]Connection), builds: make(map[string]uint64),
		followers: nil, puts: 0, mu: sync.RWMutex{},
	}
}

// All returns the listed sources in the order the sidebar shows them.
//
// Returns:
//   - []Connection: the sources, in a new slice.
func (r *Registry) All() []Connection {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return slices.SortedFunc(maps.Values(r.listed), Compare)
}

// Built returns the number of the last put of the listed source with key. No two puts have the same number, even
// when a source is removed and its key is listed again.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - uint64: the number [Listing.Builds] gives, or 0 for a key the registry does not list.
func (r *Registry) Built(key string) uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.builds[key]
}

// Links reads what links name through the first listed source that reads links and could be built,
// in the order of [Registry.All]. A source signed in again or removed hands the links to the one in
// its place.
//
// Parameters:
//   - ctx: bounds the reads.
//   - links: the links, in order.
//
// Returns:
//   - []catalog.Track: the tracks the links name, in order.
//   - int: the index of the one to play first.
//   - error: an error while no source reads links, or the failure of the first link that cannot be
//     read. That failure includes the link's place, counted from 1.
func (r *Registry) Links(ctx context.Context, links []string) ([]catalog.Track, int, error) {
	reader := r.linker()
	if reader == nil {
		return nil, 0, errNoLinks
	}

	var (
		tracks []catalog.Track
		start  int
	)

	for i, raw := range links {
		read, at, err := reader.Link(ctx, raw)
		if err != nil {
			return nil, 0, fmt.Errorf("link %d: %w", i+1, err)
		}

		if i == 0 {
			start = at
		}

		tracks = append(tracks, read...)
	}

	return tracks, start, nil
}

// Lookup returns the player of the source with key.
//
// Parameters:
//   - key: the source's key, such as local or subsonic:3.
//
// Returns:
//   - Player: the player.
//   - error: a failure that quotes the key, for a key with no player.
func (r *Registry) Lookup(key string) (Player, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	player, ok := r.players[key]
	if !ok {
		return Player{}, fmt.Errorf("%w: %q", errUnknownSource, key)
	}

	return player, nil
}

// Named returns the name of the listed source with key.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - string: the name.
//   - bool: whether a source with key is listed.
func (r *Registry) Named(key string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	conn, ok := r.listed[key]

	return conn.Name, ok
}

// Offer gives the listed source with key the orders it lists in, and leaves the rest of it as it
// is.
//
// The source does not count as built again. Offer ignores a key the registry does not list, orders worked out
// for an earlier build of the source, and the orders the source lists in already.
//
// Parameters:
//   - key: the source's key.
//   - build: the source's number in [Listing.Builds] that the orders were worked out for.
//   - orders: the orders, which Offer copies.
func (r *Registry) Offer(key string, build uint64, orders *Sorting) {
	r.mu.Lock()
	defer r.mu.Unlock()

	conn, ok := r.listed[key]
	if !ok || r.builds[key] != build {
		return
	}

	if offered := conn.Sorting(); offered.Equal(orders) {
		return
	}

	conn.Sorts, conn.Reversible = slices.Clone(orders.Albums), slices.Clone(orders.Reversible)
	conn.ArtistSorts, conn.TrackSorts = slices.Clone(orders.Artists), slices.Clone(orders.Tracks)
	r.listed[key] = conn

	r.publish()
}

// Put lists a source in place of any with its key, and its player plays the source's items. A
// source that could not be built has its Err set and plays nothing.
//
// Parameters:
//   - conn: the source.
func (r *Registry) Put(conn *Connection) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.listed[conn.Key] = *conn
	r.puts++

	r.builds[conn.Key] = r.puts

	defer r.publish()

	if conn.Err != nil {
		delete(r.players, conn.Key)

		return
	}

	r.players[conn.Key] = conn.Player
}

// Register adds the player of a source that is not listed, such as the stations, in place of any
// with its key.
//
// Parameters:
//   - key: the source's key.
//   - player: the source's player.
func (r *Registry) Register(key string, player Player) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.players[key] = player
}

// Remove drops the source with key, which lists and plays no more. A key the registry does not hold
// changes nothing.
//
// Parameters:
//   - key: the source's key.
func (r *Registry) Remove(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, listed := r.listed[key]

	delete(r.listed, key)
	delete(r.builds, key)
	delete(r.players, key)

	if listed {
		r.publish()
	}
}

// Rename gives the listed source with key the name the sidebar shows, and leaves its player as it
// is. A key the registry does not list changes nothing.
//
// Parameters:
//   - key: the source's key.
//   - name: the source's display name.
func (r *Registry) Rename(key, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	conn, ok := r.listed[key]
	if ok && conn.Name != name {
		conn.Name = name
		r.listed[key] = conn
		r.publish()
	}
}

// SetInSearch records whether a search of every source includes one listed source. A key the
// registry does not list changes nothing.
//
// Parameters:
//   - key: the source's key.
//   - on: whether the source is in search.
func (r *Registry) SetInSearch(key string, on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	conn, ok := r.listed[key]
	if !ok {
		return
	}

	was := conn.InSearch

	conn.InSearch = on
	r.listed[key] = conn

	if conn.InSearch != was {
		r.publish()
	}
}

// Stars returns the server that keeps the favorites of the listed source with key.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - Starrer: the server, or nil for a source that is not connected or keeps no favorites.
//   - bool: whether a source with key is listed.
func (r *Registry) Stars(key string) (Starrer, bool) { //nolint:ireturn // A source holds it as an interface.
	r.mu.RLock()
	defer r.mu.RUnlock()

	conn, ok := r.listed[key]

	return conn.Stars, ok
}

// linker returns the first listed source that reads links and could be built.
//
// Returns:
//   - Linker: the source's reader, or nil while none reads links.
//
//nolint:ireturn // The registry hands back the reader the source carries.
func (r *Registry) linker() Linker {
	all := r.All()

	for i := range all {
		if all[i].Link != nil && all[i].Err == nil {
			return all[i].Link
		}
	}

	return nil
}

// Compare orders sources as the sidebar lists them. The local files come first, and the others
// follow by name ignoring case, then by name, then by key, which is the rule [CompareNamed] holds.
//
// Parameters:
//   - a: one source.
//   - b: the other.
//
// Returns:
//   - int: negative when a comes first, positive when b does, and zero for the same source.
//
//nolint:gocritic // slices.SortFunc hands the comparison its elements by value.
func Compare(a, b Connection) int {
	return CompareNamed(a.Key, a.Name, b.Key, b.Name)
}

// CompareNamed orders two sources by their keys and names alone, for lists that hold sources as
// values of their own. The local files come first, and the others follow by name ignoring case,
// then by name, then by key.
//
// Parameters:
//   - aKey: the key of one source.
//   - aName: the name of that source.
//   - bKey: the key of the other source.
//   - bName: the name of the other source.
//
// Returns:
//   - int: negative when a comes first, positive when b does, and zero for the same source.
func CompareNamed(aKey, aName, bKey, bName string) int {
	return cmp.Or(
		boolOrder(bKey == LocalKey, aKey == LocalKey),
		strings.Compare(strings.ToLower(aName), strings.ToLower(bName)),
		strings.Compare(aName, bName),
		strings.Compare(aKey, bKey),
	)
}

// boolOrder orders false before true.
//
// Parameters:
//   - a: one value.
//   - b: the other.
//
// Returns:
//   - int: negative when only b is true, positive when only a is, and zero when they agree.
func boolOrder(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

// Equal reports whether two sets of orders list the same orders in the same menu order.
//
// Parameters:
//   - other: the other orders.
//
// Returns:
//   - bool: whether they do.
func (s *Sorting) Equal(other *Sorting) bool {
	return slices.Equal(s.Albums, other.Albums) && slices.Equal(s.Reversible, other.Reversible) &&
		slices.Equal(s.Artists, other.Artists) && slices.Equal(s.Tracks, other.Tracks)
}
