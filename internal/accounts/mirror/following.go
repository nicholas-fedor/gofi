// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"iter"
	"maps"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// plan is how a server's copies are brought up to date.
type plan int

// following is what the keeper's run knows of the listed sources.
type following struct {
	// servers are the listed servers the mirror copies, by source key.
	servers map[string]source.Mirrored
	// stars are the listed servers that keep favorites, by source key.
	stars map[string]source.Starrer
	// builds holds the registry's number of each listed source's build, by source key, or nil until the first
	// listing.
	builds map[string]uint64
	// revisions are the revisions of the listed sources, by source key.
	revisions map[string]int64
	// own holds the orders each listed server itself lists in by source key.
	own map[string]source.Sorting
	// due holds how to bring each server that waits for it up to date, by source key.
	due map[string]plan
}

// The plans for bringing a server's copies up to date, from the least thorough to the most.
const (
	// check copies what the server says has changed.
	check plan = iota + 1
	// again copies everything, whatever the server says.
	again
)

// origin returns the origin of a listed source.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Origin: the origin, with the revision of the listing the keeper follows.
func (f *following) origin(key string) source.Origin {
	return source.Origin{Key: key, Revision: f.revisions[key]}
}

// take takes in what gofi lists now. Each listed server waits for a check when it is listed for the
// first time or was built again.
//
// Parameters:
//   - listing: the listed sources.
//
// Returns:
//   - bool: whether the mirror may have copies no listed source reads. That is so at the first listing, and
//     when the listed sources or their revisions differ from the ones before.
func (f *following) take(listing *source.Listing) bool {
	servers := make(map[string]source.Mirrored, len(f.servers))
	stars := make(map[string]source.Starrer, len(f.stars))
	builds := make(map[string]uint64, len(listing.Sources))
	revisions := make(map[string]int64, len(listing.Sources))
	own := make(map[string]source.Sorting, len(f.servers))

	for i := range listing.Sources {
		conn := &listing.Sources[i]
		built := listing.Builds[conn.Key]
		before, followed := f.builds[conn.Key]
		rebuilt := followed && before != built

		builds[conn.Key], revisions[conn.Key] = built, conn.Revision

		if conn.Mirror == nil {
			continue
		}

		servers[conn.Key] = conn.Mirror
		own[conn.Key] = f.own[conn.Key]

		if conn.Stars != nil {
			stars[conn.Key] = conn.Stars
		}

		// A source offers its server's own orders when it is built. Later listings offer the orders
		// the keeper told the registry.
		if rebuilt || !followed {
			f.due[conn.Key] = max(f.due[conn.Key], check)
			own[conn.Key] = conn.Sorting()
		}
	}

	stale := f.builds == nil || !maps.Equal(f.revisions, revisions)

	f.servers, f.stars, f.builds, f.revisions, f.own = servers, stars, builds, revisions, own

	return stale
}

// wait makes servers wait to be brought up to date. A server that waits for a more thorough copy
// keeps waiting for that one.
//
// Parameters:
//   - keys: the keys of the servers' sources.
//   - how: how to bring them up to date.
func (f *following) wait(keys iter.Seq[string], how plan) {
	for key := range keys {
		f.due[key] = max(f.due[key], how)
	}
}
