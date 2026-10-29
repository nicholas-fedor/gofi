// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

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

// Check returns whether each track can still play, such as a playlist's entries or a favorite
// track.
//
// Parameters:
//   - ctx: bounds the queries.
//   - items: the tracks' items.
//
// Returns:
//   - []Availability: one per item.
//   - error: the query failure.
func (c *Checker) Check(ctx context.Context, items []playback.Item) ([]Availability, error) {
	keys, err := c.accountKeys(ctx)
	if err != nil {
		return nil, err
	}

	episodes, err := c.episodes(ctx, items)
	if err != nil {
		return nil, err
	}

	found := make([]Availability, 0, len(items))

	for i := range items {
		item := &items[i]

		switch {
		case item.Source == source.LocalKey:
			found = append(found, c.file(item.Ref))
		case item.Source == source.PodcastKey && episodes[item.Ref]:
			found = append(found, Available)
		case item.Source == source.PodcastKey:
			found = append(found, Missing)
		case keys[item.Source]:
			found = append(found, Available)
		default:
			found = append(found, SourceGone)
		}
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
func (c *Checker) episodes(ctx context.Context, items []playback.Item) (map[string]bool, error) {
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
