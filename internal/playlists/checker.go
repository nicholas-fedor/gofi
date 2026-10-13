// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Availability tells whether a playlist entry can still play.
type Availability int

// Checker tells which playlist entries can still play. The library's own reads what the
// database records and the local files, and asks no server, so a server that is down is not
// taken for gone.
type Checker interface {
	// Check returns whether each item can still play, in the order of items.
	//
	// Parameters:
	//   - ctx: bounds the check.
	//   - items: the entries' items.
	//
	// Returns:
	//   - []Availability: one per item.
	//   - error: the check failure.
	Check(ctx context.Context, items []playback.Item) ([]Availability, error)
}

// StoreChecker tells which entries can still play from what a database records and the local
// files: a server's or YouTube account's entries while its account is there, a podcast episode
// while gofi keeps it, and a local file while it is a regular file.
type StoreChecker struct {
	// db is the database.
	db *store.Store
	// stat reads a local file's details, as [os.Stat] does.
	stat func(name string) (fs.FileInfo, error)
}

// The availabilities of an entry.
const (
	// Available is an entry that can play.
	Available Availability = iota
	// SourceGone is an entry whose source gofi no longer has, such as a removed server.
	SourceGone
	// Missing is an entry its source no longer holds, such as a moved file or a removed
	// podcast's episode.
	Missing
)

var _ Checker = (*StoreChecker)(nil)

// NewChecker returns the check of the entries of the playlists in db.
//
// Parameters:
//   - db: the database.
//   - stat: reads a local file's details, such as [os.Stat].
//
// Returns:
//   - *StoreChecker: the check.
func NewChecker(db *store.Store, stat func(name string) (fs.FileInfo, error)) *StoreChecker {
	return &StoreChecker{db: db, stat: stat}
}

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

// Check returns whether each item can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//   - items: the entries' items.
//
// Returns:
//   - []Availability: one per item.
//   - error: the query failure.
func (c *StoreChecker) Check(ctx context.Context, items []playback.Item) ([]Availability, error) {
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
		case item.Source == local.Name:
			found = append(found, c.file(item.Ref))
		case item.Source == podcasts.SourceName && episodes[item.Ref]:
			found = append(found, Available)
		case item.Source == podcasts.SourceName:
			found = append(found, Missing)
		case keys[item.Source]:
			found = append(found, Available)
		default:
			found = append(found, SourceGone)
		}
	}

	return found, nil
}

// accountKeys returns the source keys of the accounts the database keeps, as [remote.Key] names
// them in the registry.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the keys.
//   - error: the query failure.
func (c *StoreChecker) accountKeys(ctx context.Context) (map[string]bool, error) {
	accts, err := accounts.List(ctx, c.db)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	keys := make(map[string]bool, len(accts))
	for i := range accts {
		keys[remote.Key(&accts[i])] = true
	}

	return keys, nil
}

// episodes returns which of the podcast episodes among items gofi keeps.
//
// Parameters:
//   - ctx: bounds the query.
//   - items: the entries' items.
//
// Returns:
//   - map[string]bool: the refs of the episodes kept.
//   - error: the query failure.
func (c *StoreChecker) episodes(ctx context.Context, items []playback.Item) (map[string]bool, error) {
	ids := make([]string, 0, len(items))

	for i := range items {
		if items[i].Source != podcasts.SourceName {
			continue
		}

		id, err := podcasts.ParseRef(items[i].Ref)
		if err == nil {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}

	kept := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return kept, nil
	}

	// One JSON array holds every ID, however many there are.
	rows, err := c.db.Read().QueryContext(ctx,
		`SELECT id FROM episodes WHERE id IN (SELECT value FROM json_each(?))`, "["+strings.Join(ids, ",")+"]")
	if err != nil {
		return nil, fmt.Errorf("find episodes: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var id int64

		err = rows.Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("find episodes: %w", err)
		}

		kept[podcasts.Ref(id)] = true
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("find episodes: %w", err)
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
func (c *StoreChecker) file(path string) Availability {
	if !filepath.IsAbs(path) {
		return Missing
	}

	info, err := c.stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Missing
	}

	return Available
}
