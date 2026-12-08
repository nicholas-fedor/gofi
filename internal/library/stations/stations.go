// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Station is an internet radio station. Each detail is "", 0 or false while neither the user
// nor radio-browser gave it and the station's stream has not reported it.
type Station struct {
	// Added is when the station was added.
	Added time.Time
	// Name is what the user calls the station.
	Name string
	// URL is the stream address.
	URL string
	// Genre is the station's genre, such as Ambient / downtempo.
	Genre string
	// Codec labels the stream's codec as [audio.Codec.String] does, such as MP3.
	Codec string
	// Country is the station's two-letter country code in upper case, such as "US".
	Country string
	// Description is the station's description, such as Ambient beats & grooves.
	Description string
	// Homepage is the station's web site.
	Homepage string
	// Logo is the link to the station's logo, as radio-browser.info lists it, which shows in the
	// cover's place while the station's stream gives no art.
	Logo string
	// UUID is the station's ID in radio-browser.info, in lower case, for a station added from
	// there. A play of it tells radio-browser it was started.
	UUID string
	// ID identifies the station.
	ID int64
	// Kbps is the stream's bitrate in kilobits per second.
	Kbps int
	// Variable reports whether the bitrate follows the music, as a lossless stream's does. The
	// bitrate in kilobits per second is then only approximate.
	Variable bool
}

// Details are what is known of a station when it is added. They are what the user says and, for
// a station picked from radio-browser.info, what the directory lists. Each is "", 0 or false when
// not known. The station's stream fills it when it reports it.
type Details struct {
	// Genre is the station's genre, such as Ambient / downtempo.
	Genre string
	// Country is the station's two-letter country code, such as "US", in any case.
	Country string
	// Codec labels the stream's codec as [audio.Codec.String] does, such as MP3.
	Codec string
	// Homepage is the station's web site, an http or https URL.
	Homepage string
	// Logo is the link to the station's logo, an http or https URL.
	Logo string
	// UUID is the station's ID in radio-browser.info.
	UUID string
	// Kbps is the stream's bitrate in kilobits per second.
	Kbps int
	// Variable reports whether the bitrate follows the music, as a lossless or HLS stream's does.
	// It counts only with a codec.
	Variable bool
}

// Limits of a station's names and details.
const (
	// maxName is the longest station name or genre, in characters.
	maxName = 100
	// maxText is the longest description, in characters.
	maxText = 200
	// countryLength is the length of a country code.
	countryLength = 2
	// maxURL is the longest homepage or logo link, in bytes.
	maxURL = 2048
	// maxKbps is the highest bitrate taken as real.
	maxKbps = 100_000
)

var (
	// ErrExists is returned by [Library.AddStation] and [Library.UpdateStation] for a name already
	// in use.
	ErrExists = refusal.New("a station with that name already exists")
	// ErrNoStation is returned for a name no station has.
	ErrNoStation = refusal.New("no station with that name")
	// errBadName is returned for an empty or overlong name.
	//
	// It is also returned for a name that holds control characters, which would reach a terminal or
	// a desktop as they are.
	errBadName = refusal.New("station names must be 1 to 100 characters, without control characters")
	// errBadURL is returned for a stream URL that is not http or https.
	//
	// It is also returned for one that holds a user name or password, which would be stored and
	// shown with the station.
	errBadURL = refusal.New("stream URL must start with http:// or https:// and hold no user name or password")
	// errBadGenre is returned for an overlong genre.
	errBadGenre = refusal.New("genres must be at most 100 characters")
	// errBadCountry is returned for a country code that is not two letters.
	errBadCountry = refusal.New("country codes must be two letters, such as US")
	// errBadDetails is returned for any of these:
	//   - an overlong codec.
	//   - a homepage that is not an http or https URL.
	//   - a station ID that is not a UUID.
	//   - a bitrate out of range.
	errBadDetails = refusal.New("invalid station details")
)

// add records a station with the details known of it, as [Library.AddStation] does, without
// telling of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: what is known of the station.
//
// Returns:
//   - Station: the recorded station.
//   - error: a refusal of a bad name or of a URL that is not http or https, a refusal of an
//     overlong genre, a refusal of a country code that is not two letters, a refusal of invalid
//     details, [ErrExists], or the write failure.
func (l *Library) add(ctx context.Context, name, rawURL string, details Details) (Station, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return Station{}, errBadName
	}

	err := checkURL(rawURL)
	if err != nil {
		return Station{}, err
	}

	details, err = checkDetails(details)
	if err != nil {
		return Station{}, err
	}

	added := Station{
		Added: time.Now().Truncate(time.Second), Name: name, URL: rawURL, Genre: details.Genre,
		Codec: details.Codec, Country: details.Country, Description: "", Homepage: details.Homepage,
		Logo: details.Logo, UUID: details.UUID, ID: 0, Kbps: details.Kbps, Variable: details.Variable,
	}

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		var exists int

		scanErr := tx.QueryRowContext(ctx, `SELECT count(*) FROM radio_stations WHERE name = ?`, name).
			Scan(&exists)
		if scanErr != nil {
			return fmt.Errorf("check name: %w", scanErr)
		}

		if exists > 0 {
			return fmt.Errorf("%w: %s", ErrExists, name)
		}

		// A detail left out is stored as NULL, which the stream's report can fill.
		insertErr := tx.QueryRowContext(ctx, `INSERT INTO radio_stations
				(name, url, added, genre, country, codec, kbps, variable, homepage, logo, uuid)
			VALUES (?, ?, ?, nullif(?, ''), nullif(?, ''), nullif(?, ''), nullif(?, 0), ?, nullif(?, ''),
				nullif(?, ''), nullif(?, ''))
			RETURNING id`, name, rawURL, added.Added.Unix(), details.Genre, details.Country, details.Codec,
			details.Kbps, variableOf(&details), details.Homepage, details.Logo, details.UUID).Scan(&added.ID)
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

// checkURL reports whether rawURL can be a stream URL. The failure shows the URL without its
// query string, where a station can have a listener key.
//
// Parameters:
//   - rawURL: the URL.
//
// Returns:
//   - error: a refusal of a URL that is not http or https, or nil.
func checkURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%w: %q", errBadURL, httpx.RedactURL(rawURL))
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

// RemoveStation deletes the station with name, and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//
// Returns:
//   - error: [ErrNoStation], or the write failure.
func (l *Library) RemoveStation(ctx context.Context, name string) error {
	var removed int64

	err := l.db.Write(ctx, func(tx *sql.Tx) error {
		var execErr error

		removed, execErr = store.Affected(ctx, tx, `DELETE FROM radio_stations WHERE name = ?`, strings.TrimSpace(name))
		if execErr != nil {
			return fmt.Errorf("delete: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove station: %w", err)
	}

	if removed == 0 {
		return fmt.Errorf("%w: %s", ErrNoStation, name)
	}

	l.changed()

	return nil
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
	found, err := store.Rows(ctx, db.Read(), scanStation, `
		SELECT id, name, url, added, coalesce(genre, ''), coalesce(codec, ''), coalesce(kbps, 0),
			coalesce(variable, 0), coalesce(country, ''), coalesce(description, ''), coalesce(homepage, ''),
			coalesce(logo, ''), coalesce(uuid, '')
		FROM radio_stations `+clause, args...)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	return found, nil
}

// scanStation reads one row that query reads.
//
// Parameters:
//   - rows: the rows, at the row to read.
//
// Returns:
//   - Station: the station.
//   - error: the scan failure.
func scanStation(rows *sql.Rows) (Station, error) {
	var (
		station Station
		added   int64
	)

	err := rows.Scan(&station.ID, &station.Name, &station.URL, &added, &station.Genre, &station.Codec,
		&station.Kbps, &station.Variable, &station.Country, &station.Description, &station.Homepage,
		&station.Logo, &station.UUID)
	if err != nil {
		return Station{}, fmt.Errorf("read station: %w", err)
	}

	station.Added = time.Unix(added, 0)

	return station, nil
}

// validName reports whether a station name can be kept: 1 to 100 characters of UTF-8, none of
// them a control character or a bidirectional control.
//
// Parameters:
//   - name: the name, trimmed.
//
// Returns:
//   - bool: whether the name is valid.
func validName(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxName {
		return false
	}

	return !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	})
}
