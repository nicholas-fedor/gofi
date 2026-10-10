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

// Station is an internet radio station. Each detail is "", 0 or false while neither the user
// gave it nor the station's stream reported it.
type Station struct {
	// Added is when the station was added.
	Added time.Time
	// Name is what the user calls the station.
	Name string
	// URL is the stream address.
	URL string
	// Genre is the station's genre, such as Ambient / downtempo.
	Genre string
	// Codec labels the stream's codec as [audio.CodecLabel] does, such as MP3.
	Codec string
	// Country is the station's two-letter country code in upper case, such as US.
	Country string
	// Description is the station's description, such as Ambient beats & grooves.
	Description string
	// ID identifies the station.
	ID int64
	// Kbps is the stream's bitrate in kilobits per second.
	Kbps int
	// Variable reports whether the bitrate follows the music, as a lossless stream's does, so
	// Kbps is only approximate.
	Variable bool
}

// Details are what the user says about a station when adding it. Each is "" when not given.
type Details struct {
	// Genre is the station's genre, such as Ambient / downtempo.
	Genre string
	// Country is the station's two-letter country code, such as US, in any case.
	Country string
}

// Limits of a station's names and details.
const (
	// maxName is the longest station name or genre, in bytes.
	maxName = 100
	// maxText is the longest description, in bytes.
	maxText = 200
	// countryLength is the length of a country code.
	countryLength = 2
)

var (
	// ErrExists is returned by [Add] for a name already in use.
	ErrExists = errors.New("a station with that name already exists")
	// ErrNoStation is returned for a name no station has.
	ErrNoStation = errors.New("no station with that name")
	// ErrBadName is returned for an empty or overlong name.
	ErrBadName = errors.New("station names must be 1 to 100 characters")
	// ErrBadURL is returned for a stream URL that is not http or https.
	ErrBadURL = errors.New("stream URL must start with http:// or https://")
	// ErrBadGenre is returned for an overlong genre.
	ErrBadGenre = errors.New("genres must be at most 100 characters")
	// ErrBadCountry is returned for a country code that is not two letters.
	ErrBadCountry = errors.New("country codes must be two letters, such as US")
)

// Add records a station without details, which its stream reports when it plays.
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
	return AddDetailed(ctx, db, name, rawURL, Details{Genre: "", Country: ""})
}

// AddDetailed records a station with the details the user gave. The details the user left out
// stay unknown until the station's stream reports them.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: what the user says about the station.
//
// Returns:
//   - Station: the recorded station.
//   - error: [ErrBadName], [ErrBadURL], [ErrBadGenre], [ErrBadCountry], [ErrExists], or the
//     write failure.
func AddDetailed(ctx context.Context, db *store.Store, name, rawURL string, details Details) (Station, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxName {
		return Station{}, ErrBadName
	}

	err := CheckURL(rawURL)
	if err != nil {
		return Station{}, err
	}

	details, err = checkDetails(details)
	if err != nil {
		return Station{}, err
	}

	added := Station{
		Added: time.Now().Truncate(time.Second), Name: name, URL: rawURL, Genre: details.Genre, Codec: "",
		Country: details.Country, Description: "", ID: 0, Kbps: 0, Variable: false,
	}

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

		// A detail the user left out stays NULL, so the stream's report can fill it.
		insertErr := tx.QueryRowContext(ctx, `INSERT INTO radio_stations (name, url, added, genre, country)
			VALUES (?, ?, ?, nullif(?, ''), nullif(?, ''))
			RETURNING id`, name, rawURL, added.Added.Unix(), details.Genre, details.Country).Scan(&added.ID)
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

// checkDetails trims the details the user gave and checks them.
//
// Parameters:
//   - details: the details as given.
//
// Returns:
//   - Details: the details trimmed, with the country code in upper case.
//   - error: [ErrBadGenre] or [ErrBadCountry].
func checkDetails(details Details) (Details, error) {
	details.Genre = strings.TrimSpace(details.Genre)
	if len(details.Genre) > maxName {
		return Details{}, ErrBadGenre
	}

	details.Country = strings.ToUpper(strings.TrimSpace(details.Country))

	letters := strings.IndexFunc(details.Country, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0
	if details.Country != "" && (len(details.Country) != countryLength || !letters) {
		return Details{}, fmt.Errorf("%w: %q", ErrBadCountry, details.Country)
	}

	return details, nil
}

// query reads stations matching a WHERE or ORDER BY clause. Unknown details read as their zero
// values.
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
	rows, err := db.Read().QueryContext(ctx, `
		SELECT id, name, url, added, coalesce(genre, ''), coalesce(codec, ''), coalesce(kbps, 0),
			coalesce(variable, 0), coalesce(country, ''), coalesce(description, '')
		FROM radio_stations `+clause, args...)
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

		err = rows.Scan(&station.ID, &station.Name, &station.URL, &added, &station.Genre, &station.Codec,
			&station.Kbps, &station.Variable, &station.Country, &station.Description)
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
