// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"
	"iter"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Keeper keeps the copies of the music servers' listings current while gofi runs. It follows the
// sources gofi lists and brings one server's copies up to date at a time:
//   - each server's as gofi starts, and those of each server added later.
//   - every server's every 15 minutes, which costs one request while the server says its library
//     is as it was.
//   - a refreshed source's, which it copies again whatever the server says.
//   - an edited source's, which it deletes first, since the source may name another server now.
//
// A server that scans its library is asked again a minute later. The keeper deletes the copies of
// a source that is no longer listed.
//
// It also tells the registry which orders each server's source lists in, as [Store.Sorting] gives
// them: the server's own until a first copy is whole, and every order a copy lists in from then on.
type Keeper struct {
	// store holds the copies.
	store *Store
	// log receives the copies that fail.
	log *zerolog.Logger
	// wake tells the keeper's run that a source was asked for. It buffers one signal, so asking
	// never waits.
	wake chan struct{}
	// asked holds the keys of the sources to copy again whatever their servers say.
	asked map[string]struct{}
	// mu guards asked.
	mu sync.Mutex
}

// plan is how a server's copies are brought up to date.
type plan int

// following is what the keeper's run knows of the listed sources.
type following struct {
	// servers are the listed servers the mirror copies, by source key.
	servers map[string]source.Mirrored
	// builds counts the times each listed source was built, by source key. It is nil until the
	// first listing.
	builds map[string]uint64
	// own holds the orders each listed server itself lists in, as its source named them when it
	// was built, by source key.
	own map[string]source.Sorting
	// due holds how to bring each server that waits for it up to date, by source key.
	due map[string]plan
}

// The plans for bringing a server's copies up to date, the more thorough the higher.
const (
	// check copies what the server says has changed.
	check plan = iota + 1
	// again copies everything, whatever the server says.
	again
)

const (
	// interval is how long the keeper waits between two checks of every server.
	interval = 15 * time.Minute
	// busyRetry is how long the keeper waits before it asks a server that scans its library again.
	busyRetry = time.Minute
)

// NewKeeper returns a keeper of the copies in store. It copies nothing until [Keeper.Run].
//
// Parameters:
//   - store: holds the copies.
//   - log: receives the copies that fail.
//
// Returns:
//   - *Keeper: the keeper.
func NewKeeper(store *Store, log *zerolog.Logger) *Keeper {
	return &Keeper{store: store, log: log, wake: make(chan struct{}, 1), asked: map[string]struct{}{}, mu: sync.Mutex{}}
}

// Resync asks for the copies of a source to be made again, whatever its server says of its
// library. It returns at once, and [Keeper.Run] makes the copies.
//
// Parameters:
//   - key: the source's key.
func (k *Keeper) Resync(key string) {
	k.mu.Lock()

	k.asked[key] = struct{}{}
	k.mu.Unlock()

	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// Run updates the copies of the sources' servers until its context ends.
//
// Parameters:
//   - ctx: the keeper's lifetime, which bounds every request and write.
//   - registry: lists the sources, whose servers the keeper follows.
//   - changed: is told the key of each source whose listings read other rows than before.
func (k *Keeper) Run(ctx context.Context, registry *source.Registry, changed func(key string)) {
	listings := registry.Subscribe(ctx)

	every := time.NewTicker(interval)
	defer every.Stop()

	retry := time.NewTimer(busyRetry)
	defer retry.Stop()

	retry.Stop()

	known := following{
		servers: map[string]source.Mirrored{}, builds: nil, own: map[string]source.Sorting{}, due: map[string]plan{},
	}

	// The registry hears of a source's orders before the listings are told to read its new copy.
	copied := func(key string) {
		k.offer(ctx, registry, &known, key)
		changed(key)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case listing, ok := <-listings:
			if !ok {
				return
			}

			k.follow(ctx, &known, &listing)

			for key := range known.servers {
				k.offer(ctx, registry, &known, key)
			}
		case <-every.C:
			known.wait(maps.Keys(known.servers), check)
		case <-retry.C:
		case <-k.wake:
			known.wait(maps.Keys(k.takeAsked()), again)
		}

		if k.copyDue(ctx, &known, copied) {
			retry.Reset(busyRetry)
		}
	}
}

// copyDue brings the copies of each server that waits for it up to date, one server at a time, by
// source key. A server that scans its library keeps waiting. A server whose copy fails waits for
// the next check of every server.
//
// Parameters:
//   - ctx: bounds every request and write.
//   - known: the listed servers and the ones that wait.
//   - changed: is told the key of each source whose listings read other rows than before.
//
// Returns:
//   - bool: whether a server still waits because it scans its library.
func (k *Keeper) copyDue(ctx context.Context, known *following, changed func(key string)) bool {
	busy := false

	for _, key := range slices.Sorted(maps.Keys(known.due)) {
		server, listed := known.servers[key]
		if !listed {
			delete(known.due, key)

			continue
		}

		var (
			moved bool
			err   error
		)

		if known.due[key] == again {
			err = k.store.Resync(ctx, key, server)
			moved = err == nil
		} else {
			moved, err = k.store.Sync(ctx, key, server)
		}

		if moved {
			changed(key)
		}

		switch {
		case ctx.Err() != nil:
			return false
		case errors.Is(err, source.ErrLibraryBusy):
			busy = true

			continue
		case err != nil:
			k.log.Warn().Err(err).Str("source", key).Msg("could not copy a server's listings")
		default:
		}

		delete(known.due, key)
	}

	return busy
}

// follow takes in what gofi lists now, as the keeper's run knows it afterwards. It deletes the
// copies of each source that was built again or is no longer listed, and at the first listing
// those of every source gofi does not list. A failed delete is logged, and the next check copies
// over what it left.
//
// Parameters:
//   - ctx: bounds the deletes.
//   - known: the listed sources as the run knew them.
//   - listing: the listed sources.
func (k *Keeper) follow(ctx context.Context, known *following, listing *source.Listing) {
	first := known.builds == nil
	stale := known.take(listing)

	var err error

	if first {
		err = k.store.Prune(ctx, slices.Collect(maps.Keys(known.builds)))
	}

	for _, key := range stale {
		err = errors.Join(err, k.store.Drop(ctx, key))
	}

	if err != nil && ctx.Err() == nil {
		k.log.Warn().Err(err).Msg("could not delete the copies of sources that changed")
	}
}

// offer tells the registry which orders a server's source lists in, with the copies the mirror
// has of its listings now. A failure to read the copies is logged, and the source keeps the
// orders it had.
//
// Parameters:
//   - ctx: bounds the queries.
//   - registry: lists the source.
//   - known: the listed servers, with the orders each lists in itself.
//   - key: the key of the server's source.
func (k *Keeper) offer(ctx context.Context, registry *source.Registry, known *following, key string) {
	own, listed := known.own[key]
	if !listed {
		return
	}

	orders, err := k.store.Sorting(ctx, key, &own)
	if err != nil {
		if ctx.Err() == nil {
			k.log.Warn().Err(err).Str("source", key).Msg("could not read the orders of a server's copies")
		}

		return
	}

	registry.Offer(key, &orders)
}

// takeAsked returns the sources asked for since the last call.
//
// Returns:
//   - map[string]struct{}: the keys of the sources.
func (k *Keeper) takeAsked() map[string]struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()

	asked := k.asked

	k.asked = map[string]struct{}{}

	return asked
}

// take takes in what gofi lists now. Each listed server waits for a check when it is listed for
// the first time or was built again, as an edit builds it.
//
// Parameters:
//   - listing: the listed sources.
//
// Returns:
//   - []string: the keys of the sources whose copies no longer hold: each one built again, since
//     it may name another server now, and each one no longer listed.
func (f *following) take(listing *source.Listing) []string {
	servers := make(map[string]source.Mirrored, len(f.servers))
	builds := make(map[string]uint64, len(listing.Sources))
	own := make(map[string]source.Sorting, len(f.servers))

	var stale []string

	for i := range listing.Sources {
		conn := &listing.Sources[i]
		built := listing.Builds[conn.Key]
		before, followed := f.builds[conn.Key]
		rebuilt := followed && before != built

		builds[conn.Key] = built

		if rebuilt {
			stale = append(stale, conn.Key)
		}

		if conn.Mirror == nil {
			continue
		}

		servers[conn.Key] = conn.Mirror
		own[conn.Key] = f.own[conn.Key]

		// A source offers its server's own orders when it is built. Later listings offer the orders
		// the keeper told the registry.
		if rebuilt || !followed {
			f.due[conn.Key] = max(f.due[conn.Key], check)
			own[conn.Key] = conn.Sorting()
		}
	}

	for key := range f.builds {
		if _, listed := builds[key]; !listed {
			stale = append(stale, key)
		}
	}

	f.servers, f.builds, f.own = servers, builds, own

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
