// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Servers finds the server that keeps the favorites of a source's items.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Starrer: the server, or nil for a listed source that is not connected or keeps no
//     favorites.
//   - bool: whether gofi lists the source.
type Servers func(key string) (source.Starrer, bool)

var (
	// errServerDown is returned for a favorite of an item whose server keeps the favorites while
	// gofi is not connected to it.
	errServerDown = errors.New("the server that keeps the favorite is not connected")
	// errNeedsGofi is returned for a favorite a server keeps, changed without the running gofi,
	// which alone connects to the servers.
	errNeedsGofi = refusal.New("start gofi to change the favorites a server keeps")
)

// UseServers names how the library finds the servers that keep the favorites of their items, and is
// called before the library is used. A library without it refuses to change those favorites.
//
// Parameters:
//   - servers: finds a source's server.
func (l *Library) UseServers(servers Servers) {
	l.servers = servers
}

// UseSince names what tells when a source began to give the library it gives now, and is called before the
// library is used. A library without it takes every source to have given one library.
//
// Parameters:
//   - since: returns the time by the source's key, or the zero time for a source that never changed.
func (l *Library) UseSince(since func(key string) time.Time) {
	l.since = since
}

// onServers sends a change of favorites to the servers that keep them, which are the sources gofi
// first synced with their servers. A favorite of any other source, or of a server gofi no longer
// lists, is gofi's alone.
//
// Parameters:
//   - ctx: bounds the requests.
//   - keys: the favorites.
//   - call: marks or unmarks them on one server, such as [source.Starrer.Star].
//
// Returns:
//   - error: a refusal without the running gofi, a failure for a server gofi is not connected to,
//     or the server's failure. The servers before a failure keep the change.
func (l *Library) onServers(
	ctx context.Context, keys []Key, call func(stars source.Starrer, ctx context.Context, refs source.StarRefs) error,
) error {
	owners, err := l.owners(ctx)
	if err != nil {
		return err
	}

	bySource := ownedBy(keys, owners)

	for _, src := range slices.Sorted(maps.Keys(bySource)) {
		if l.servers == nil {
			return errNeedsGofi
		}

		stars, listed := l.servers(src)

		switch {
		case !listed:
			continue
		case stars == nil:
			return fmt.Errorf("%w: %s", errServerDown, src)
		default:
		}

		err = call(stars, ctx, refsOf(bySource[src]))
		if err != nil {
			return fmt.Errorf("change %s favorites: %w", src, err)
		}
	}

	return nil
}

// owners returns the sources whose servers keep the favorites of their items.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the sources, by key.
//   - error: the query failure.
func (l *Library) owners(ctx context.Context) (map[string]bool, error) {
	rows, err := l.db.Read().QueryContext(ctx, `SELECT source FROM favorite_owners`)
	if err != nil {
		return nil, fmt.Errorf("read favorite owners: %w", err)
	}

	defer func() { _ = rows.Close() }()

	owners := map[string]bool{}

	for rows.Next() {
		var key string

		err = rows.Scan(&key)
		if err != nil {
			return nil, fmt.Errorf("read favorite owners: %w", err)
		}

		owners[key] = true
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read favorite owners: %w", err)
	}

	return owners, nil
}

// ownedBy returns the favorites a server keeps, by the key of its source.
//
// Parameters:
//   - keys: the favorites.
//   - owners: the sources whose servers keep the favorites of their items.
//
// Returns:
//   - map[string][]Key: the favorites of each such source, in the order given.
func ownedBy(keys []Key, owners map[string]bool) map[string][]Key {
	bySource := map[string][]Key{}

	for _, key := range keys {
		if owners[key.Source] && key.Kind != KindStation {
			bySource[key.Source] = append(bySource[key.Source], key)
		}
	}

	return bySource
}

// refsOf returns the refs of favorites by kind.
//
// Parameters:
//   - keys: the favorites, tracks, albums, and artists.
//
// Returns:
//   - source.StarRefs: the refs.
func refsOf(keys []Key) source.StarRefs {
	var refs source.StarRefs

	for _, key := range keys {
		switch key.Kind {
		case KindTrack:
			refs.Tracks = append(refs.Tracks, key.Ref)
		case KindAlbum:
			refs.Albums = append(refs.Albums, key.Ref)
		case KindArtist:
			refs.Artists = append(refs.Artists, key.Ref)
		case AnyKind, KindStation:
		default:
		}
	}

	return refs
}
