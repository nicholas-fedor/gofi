// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"maps"
	"slices"
)

// Listing is what a registry lists at one moment.
//
// It holds the sources, in the order of [Registry.All], and the number of each one's last put. With those
// numbers a follower tells a source built again, such as after a new sign-in, from one only renamed
// or put in search.
type Listing struct {
	// Builds holds the number of each listed source's last put, by key. No two puts have the same number.
	Builds map[string]uint64
	// Sources are the listed sources, the local files first, then the others by name.
	Sources []Connection
}

// Subscribe follows what the registry lists.
//
// The channel receives the current listing first and then the listing after each change. A change
// is a source put, removed, renamed, put in search or left out, or offering new orders. A follower
// that reads slower than the registry changes gets only the latest listing. The channel is closed
// once the context ends.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//
// Returns:
//   - <-chan Listing: the listings, with room for one.
func (r *Registry) Subscribe(ctx context.Context) <-chan Listing {
	follower := make(chan Listing, 1)

	r.mu.Lock()

	r.followers = append(r.followers, follower)
	offerListing(follower, r.listing())
	r.mu.Unlock()

	context.AfterFunc(ctx, func() {
		r.mu.Lock()
		defer r.mu.Unlock()

		r.followers = slices.DeleteFunc(r.followers, func(other chan Listing) bool { return other == follower })

		close(follower)
	})

	return follower
}

// listing returns what the registry lists now. r.mu is held.
//
// Returns:
//   - Listing: the listing, which shares nothing with the registry.
func (r *Registry) listing() Listing {
	return Listing{
		Builds:  maps.Clone(r.builds),
		Sources: slices.SortedFunc(maps.Values(r.listed), Compare),
	}
}

// publish hands each follower the listing after a change, without waiting for any of them. r.mu is
// held for writing.
func (r *Registry) publish() {
	if len(r.followers) == 0 {
		return
	}

	now := r.listing()

	for _, follower := range r.followers {
		offerListing(follower, Listing{Builds: maps.Clone(now.Builds), Sources: slices.Clone(now.Sources)})
	}
}

// offerListing puts a listing in a one-slot channel that only the registry fills, in place of a
// listing its follower has not taken yet.
//
// Parameters:
//   - follower: the channel.
//   - listing: the newest listing.
func offerListing(follower chan Listing, listing Listing) {
	select {
	case follower <- listing:
		return
	default:
	}

	select {
	case <-follower:
	default:
	}

	select {
	case follower <- listing:
	default:
	}
}
