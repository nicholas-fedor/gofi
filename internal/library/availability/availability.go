// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Availability tells whether something gofi lists, such as a playlist entry or a favorite, can
// still play.
type Availability int

// Checker tells what can still play from what the database records and the local files. It asks
// no server, so a server that is down is not taken for gone. What can still play is:
//   - a server's or a streaming account's tracks, while its account is there.
//   - a podcast episode, while gofi keeps it.
//   - a local file, while it is a regular file.
//   - a station, while the user keeps it.
type Checker struct {
	// db is the database.
	db *store.Store
	// stat reads a local file's details, as [os.Stat] does.
	stat func(name string) (fs.FileInfo, error)
}

// The availabilities.
const (
	// Available is what can play.
	Available Availability = iota
	// SourceGone is what comes from a source gofi does not have anymore, such as a removed
	// server.
	SourceGone
	// Missing is what its source does not hold anymore, such as a moved file, a removed
	// podcast's episode or a removed station.
	Missing
)

// String names an availability as the CLI shows it.
//
// Returns:
//   - string: such as available or source removed.
func (a Availability) String() string {
	switch a {
	case Available:
		return "available"
	case SourceGone:
		return "source removed"
	case Missing:
		return "missing"
	default:
		return "unknown"
	}
}

// New returns the check of what db records and the local files.
//
// Parameters:
//   - db: the database.
//   - stat: reads a local file's details, such as [os.Stat].
//
// Returns:
//   - *Checker: the check.
func New(db *store.Store, stat func(name string) (fs.FileInfo, error)) *Checker {
	return &Checker{db: db, stat: stat}
}

// Check returns whether each track can still play, such as a playlist's entries, a favorite
// track or a station's play.
//
// Parameters:
//   - ctx: bounds the queries.
//   - items: the tracks' items.
//
// Returns:
//   - []Availability: one per item.
//   - error: the query failure.
func (c *Checker) Check(ctx context.Context, items []queue.Item) ([]Availability, error) {
	keys, err := c.accountKeys(ctx)
	if err != nil {
		return nil, err
	}

	episodes, err := c.episodes(ctx, items)
	if err != nil {
		return nil, err
	}

	kept, err := c.Stations(ctx)
	if err != nil {
		return nil, err
	}

	// Podcast episodes and stations are kept one by one, so each item is looked up by its ref.
	refs := map[string]map[string]bool{source.PodcastKey: episodes, source.RadioKey: kept}

	found := make([]Availability, 0, len(items))
	for i := range items {
		found = append(found, c.of(&items[i], keys, refs))
	}

	return found, nil
}

// Sources returns the keys of the sources gofi has: the local files and the account of each
// server or streaming service the database keeps.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the keys.
//   - error: the query failure.
func (c *Checker) Sources(ctx context.Context) (map[string]bool, error) {
	keys, err := c.accountKeys(ctx)
	if err != nil {
		return nil, err
	}

	keys[source.LocalKey] = true

	return keys, nil
}

// Stations returns the IDs of the stations the user keeps.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the IDs, in decimal.
//   - error: the query failure.
func (c *Checker) Stations(ctx context.Context) (map[string]bool, error) {
	all, err := stations.List(ctx, c.db)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	found := make(map[string]bool, len(all))
	for i := range all {
		found[strconv.FormatInt(all[i].ID, 10)] = true
	}

	return found, nil
}

// accountKeys returns the source keys of the accounts the database keeps, as
// [accounts.Account.Key] names them in the registry.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the keys.
//   - error: the query failure.
func (c *Checker) accountKeys(ctx context.Context) (map[string]bool, error) {
	accts, err := accounts.List(ctx, c.db)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	keys := make(map[string]bool, len(accts))
	for i := range accts {
		keys[accts[i].Key()] = true
	}

	return keys, nil
}

// episodes returns which of the podcast episodes among items gofi keeps.
//
// Parameters:
//   - ctx: bounds the query.
//   - items: the tracks' items.
//
// Returns:
//   - map[string]bool: the refs of the episodes kept.
//   - error: the query failure.
func (c *Checker) episodes(ctx context.Context, items []queue.Item) (map[string]bool, error) {
	refs := make([]string, 0, len(items))

	for i := range items {
		if items[i].Source == source.PodcastKey {
			refs = append(refs, items[i].Ref)
		}
	}

	kept, err := podcasts.Kept(ctx, c.db, refs)
	if err != nil {
		return nil, fmt.Errorf("check episodes: %w", err)
	}

	return kept, nil
}

// file tells whether a local file can still play.
//
// Parameters:
//   - path: the file's absolute path.
//
// Returns:
//   - Availability: [Available] for a regular file, or [Missing].
func (c *Checker) file(path string) Availability {
	if !filepath.IsAbs(path) {
		return Missing
	}

	info, err := c.stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Missing
	}

	return Available
}

// of tells whether one track can still play.
//
// Parameters:
//   - item: the track's item.
//   - keys: the source keys of the accounts the database keeps.
//   - refs: by source key, the refs of the items gofi keeps one by one.
//
// Returns:
//   - Availability: whether it can still play.
func (c *Checker) of(item *queue.Item, keys map[string]bool, refs map[string]map[string]bool) Availability {
	held, byRef := refs[item.Source]

	switch {
	case item.Source == source.LocalKey:
		return c.file(item.Ref)
	case byRef && held[item.Ref]:
		return Available
	case byRef:
		return Missing
	case keys[item.Source]:
		return Available
	default:
		return SourceGone
	}
}
