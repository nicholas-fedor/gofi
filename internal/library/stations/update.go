// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// Change is what the user edits of a station: its name, its stream URL, and the genre and
// country they give. A genre or country left "" is unknown, so the station's stream may report
// it.
type Change struct {
	// Name is the station's new name.
	Name string
	// URL is the station's stream URL.
	URL string
	// Genre is the station's genre, such as Eclectic, or "".
	Genre string
	// Country is the station's two-letter country code, such as GB, in any case, or "".
	Country string
	// Logo is the link to the station's logo, an http or https URL, or "" for none.
	Logo string
}

// UpdateStation changes the name, the stream URL, the genre, the country and the logo of the
// station with name. It tells of the change.
// A station whose stream URL changes forgets what its old stream reported and what
// radio-browser.info listed of it: its codec, bitrate, whether that bitrate varies, its
// description and its radio-browser ID. Its new stream fills them in as it plays, and a play of
// it tells the directory nothing. Its homepage stays.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station's name as it is now.
//   - change: the station's new name, stream URL, genre, country and logo.
//
// Returns:
//   - Station: the station as it is after the change.
//   - error: a refusal of a bad name or of a URL that is not http or https, a refusal of an
//     overlong genre, a refusal of a country code that is not two letters or of a logo that is not
//     an http or https URL, [ErrNoStation] for a
//     name no station has, [ErrExists] for a new name another station has, or the write failure.
func (l *Library) UpdateStation(ctx context.Context, name string, change Change) (Station, error) {
	change.Name = strings.TrimSpace(change.Name)
	if !validName(change.Name) {
		return Station{}, errBadName
	}

	change.URL = strings.TrimSpace(change.URL)

	err := checkURL(change.URL)
	if err != nil {
		return Station{}, err
	}

	details, err := checkDetails(Details{
		Genre: change.Genre, Country: change.Country, Codec: "", Homepage: "", Logo: change.Logo, UUID: "",
		Kbps: 0, Variable: false,
	})
	if err != nil {
		return Station{}, err
	}

	name = strings.TrimSpace(name)

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		return updateRow(ctx, tx, name, &change, &details)
	})
	if err != nil {
		return Station{}, fmt.Errorf("update station: %w", err)
	}

	l.changed()

	return Find(ctx, l.db, change.Name)
}

// updateRow writes a station's change within a transaction.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the transaction.
//   - name: the station's name as it is now, trimmed.
//   - change: the new name and stream URL, trimmed and checked.
//   - details: the new genre, country and logo, checked.
//
// Returns:
//   - error: [ErrNoStation], [ErrExists], or the query failure.
func updateRow(ctx context.Context, tx *sql.Tx, name string, change *Change, details *Details) error {
	var (
		id     int64
		stream string
	)

	err := tx.QueryRowContext(ctx, `SELECT id, url FROM radio_stations WHERE name = ?`, name).Scan(&id, &stream)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%w: %s", ErrNoStation, name)
	case err != nil:
		return fmt.Errorf("find station: %w", err)
	default:
	}

	var taken int

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM radio_stations WHERE name = ? AND id != ?`, change.Name, id).
		Scan(&taken)
	if err != nil {
		return fmt.Errorf("check name: %w", err)
	}

	if taken > 0 {
		return fmt.Errorf("%w: %s", ErrExists, change.Name)
	}

	_, err = tx.ExecContext(ctx, `UPDATE radio_stations SET name = ?, url = ?, genre = nullif(?, ''),
			country = nullif(?, ''), logo = nullif(?, '') WHERE id = ?`, change.Name, change.URL, details.Genre,
		details.Country, details.Logo, id)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}

	if stream == change.URL {
		return nil
	}

	// The old stream's report and the directory's listing describe another stream.
	_, err = tx.ExecContext(ctx, `UPDATE radio_stations SET codec = NULL, kbps = NULL, variable = NULL,
			description = NULL, uuid = NULL WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("forget the old stream: %w", err)
	}

	return nil
}

// checkDetails trims the details known of a station and checks them.
//
// Parameters:
//   - details: the details as given.
//
// Returns:
//   - Details: the details trimmed, with the country code and the codec in upper case and the
//     UUID in lower case.
//   - error: a refusal of an overlong genre, a refusal of a country code that is not two letters or
//     a refusal of invalid details.
func checkDetails(details Details) (Details, error) {
	details.Genre = strings.TrimSpace(details.Genre)
	if utf8.RuneCountInString(details.Genre) > maxName {
		return Details{}, errBadGenre
	}

	details.Country = strings.ToUpper(strings.TrimSpace(details.Country))

	letters := strings.IndexFunc(details.Country, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0
	if details.Country != "" && (len(details.Country) != countryLength || !letters) {
		return Details{}, fmt.Errorf("%w: %q", errBadCountry, details.Country)
	}

	details.Codec = strings.ToUpper(strings.TrimSpace(details.Codec))
	details.Homepage = strings.TrimSpace(details.Homepage)
	details.Logo = strings.TrimSpace(details.Logo)
	details.UUID = strings.ToLower(strings.TrimSpace(details.UUID))

	err := checkListing(&details)
	if err != nil {
		return Details{}, err
	}

	return details, nil
}

// checkListing checks the details radio-browser.info lists of a station.
//
// Parameters:
//   - details: the details, trimmed.
//
// Returns:
//   - error: a refusal for an overlong codec, a bitrate out of range, a homepage or a logo that
//     is not an http or https URL, or an ID that is not a UUID.
func checkListing(details *Details) error {
	switch {
	case utf8.RuneCountInString(details.Codec) > maxName:
		return fmt.Errorf("%w: codec %q", errBadDetails, details.Codec)
	case details.Kbps < 0 || details.Kbps > maxKbps:
		return fmt.Errorf("%w: bitrate %d", errBadDetails, details.Kbps)
	case details.UUID != "" && !directory.ValidID(details.UUID):
		return fmt.Errorf("%w: station id %q", errBadDetails, details.UUID)
	default:
		return checkLinks(details)
	}
}

// checkLinks checks the web addresses that radio-browser.info lists for a station: its homepage and its
// logo.
//
// Parameters:
//   - details: the details, trimmed.
//
// Returns:
//   - error: a refusal for a homepage or a logo that is not an http or https URL.
func checkLinks(details *Details) error {
	if details.Homepage != "" && !webAddress(details.Homepage) {
		return fmt.Errorf("%w: homepage %q", errBadDetails, details.Homepage)
	}

	if details.Logo != "" && !webAddress(details.Logo) {
		return fmt.Errorf("%w: logo %q", errBadDetails, details.Logo)
	}

	return nil
}

// variableOf returns what the database records of whether a station's bitrate varies:
//   - true when it does.
//   - false when the codec is known and says it does not.
//   - NULL otherwise, which the stream's report fills with the codec.
//
// Parameters:
//   - details: the station's details.
//
// Returns:
//   - any: true, false, or nil for NULL.
func variableOf(details *Details) any {
	switch {
	case details.Variable:
		return true
	case details.Codec != "":
		return false
	default:
		return nil
	}
}

// webAddress reports whether raw is an http or https URL short enough to keep.
//
// Parameters:
//   - raw: the address.
//
// Returns:
//   - bool: whether raw can be a station's homepage.
func webAddress(raw string) bool {
	return len(raw) <= maxURL && checkURL(raw) == nil
}
