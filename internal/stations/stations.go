// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Station is an internet radio station.
type Station struct {
	// Added is when the station was added.
	Added time.Time
	// Name is what the user calls the station.
	Name string
	// URL is the stream address.
	URL string
	// ID identifies the station.
	ID int64
}

// maxName is the longest station name, in bytes.
const maxName = 100

var (
	// ErrExists is returned by [Add] for a name already in use.
	ErrExists = errors.New("a station with that name already exists")
	// ErrNoStation is returned for a name no station has.
	ErrNoStation = errors.New("no station with that name")
	// ErrBadName is returned for an empty or overlong name.
	ErrBadName = errors.New("station names must be 1 to 100 characters")
	// ErrBadURL is returned for a stream URL that is not http or https.
	ErrBadURL = errors.New("stream URL must start with http:// or https://")
)

// Add records a station.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the station name.
//   - rawURL: the stream URL.
//
// Returns:
//   - Station: the recorded station.
//   - error: [ErrBadName], [ErrBadURL], [ErrExists], or the write failure.
func Add(ctx context.Context, db *store.Store, name, rawURL string) (Station, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxName {
		return Station{}, ErrBadName
	}

	err := CheckURL(rawURL)
	if err != nil {
		return Station{}, err
	}

	added := Station{Added: time.Now().Truncate(time.Second), Name: name, URL: rawURL, ID: 0}

	err = db.Write(ctx, func(tx *sql.Tx) error {
		var exists int

		scanErr := tx.QueryRowContext(ctx, `SELECT count(*) FROM radio_stations WHERE name = ?`, name).
			Scan(&exists)
		if scanErr != nil {
			return fmt.Errorf("check name: %w", scanErr)
		}

		if exists > 0 {
			return fmt.Errorf("%w: %s", ErrExists, name)
		}

		insertErr := tx.QueryRowContext(ctx, `INSERT INTO radio_stations (name, url, added) VALUES (?, ?, ?)
			RETURNING id`, name, rawURL, added.Added.Unix()).Scan(&added.ID)
		if insertErr != nil {
			return fmt.Errorf("insert: %w", insertErr)
		}

		return nil
	})
	if err != nil {
		return Station{}, fmt.Errorf("add station: %w", err)
	}

	return added, nil
}

// CheckURL reports whether rawURL can be a stream URL.
//
// Parameters:
//   - rawURL: the URL.
//
// Returns:
//   - error: [ErrBadURL], or nil.
func CheckURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: %q", ErrBadURL, rawURL)
	}

	return nil
}

// Find returns the station with name.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - name: the station name.
//
// Returns:
//   - Station: the station.
//   - error: [ErrNoStation], or the query failure.
func Find(ctx context.Context, db *store.Store, name string) (Station, error) {
	found, err := query(ctx, db, `WHERE name = ?`, strings.TrimSpace(name))
	if err != nil {
		return Station{}, err
	}

	if len(found) == 0 {
		return Station{}, fmt.Errorf("%w: %s", ErrNoStation, name)
	}

	return found[0], nil
}

// List returns every station, by name.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - []Station: the stations.
//   - error: the query failure.
func List(ctx context.Context, db *store.Store) ([]Station, error) {
	return query(ctx, db, `ORDER BY name COLLATE NOCASE`)
}

// Remove deletes the station with name.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the station name.
//
// Returns:
//   - error: [ErrNoStation], or the write failure.
func Remove(ctx context.Context, db *store.Store, name string) error {
	var removed int64

	err := db.Write(ctx, func(tx *sql.Tx) error {
		result, execErr := tx.ExecContext(ctx, `DELETE FROM radio_stations WHERE name = ?`, strings.TrimSpace(name))
		if execErr != nil {
			return fmt.Errorf("delete: %w", execErr)
		}

		removed, execErr = result.RowsAffected()
		if execErr != nil {
			return fmt.Errorf("count: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove station: %w", err)
	}

	if removed == 0 {
		return fmt.Errorf("%w: %s", ErrNoStation, name)
	}

	return nil
}

// query reads stations matching a WHERE or ORDER BY clause.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - clause: the SQL after FROM, a constant.
//   - args: the clause's arguments.
//
// Returns:
//   - []Station: the stations.
//   - error: the query failure.
func query(ctx context.Context, db *store.Store, clause string, args ...any) ([]Station, error) {
	rows, err := db.Read().QueryContext(ctx, `SELECT id, name, url, added FROM radio_stations `+clause, args...)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var found []Station

	for rows.Next() {
		var (
			station Station
			added   int64
		)

		err = rows.Scan(&station.ID, &station.Name, &station.URL, &added)
		if err != nil {
			return nil, fmt.Errorf("read station: %w", err)
		}

		station.Added = time.Unix(added, 0)
		found = append(found, station)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read stations: %w", err)
	}

	return found, nil
}
