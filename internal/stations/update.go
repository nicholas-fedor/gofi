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

	"github.com/nicholas-fedor/gofi/internal/store"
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
}

// Update changes the name, the stream URL, the genre and the country of the station with name.
// A station whose stream URL changes forgets what its old stream reported and what
// radio-browser.info listed of it: its codec, bitrate, whether that bitrate varies, its
// description and its radio-browser ID, so its new stream fills them in as it plays and a play of
// it tells the directory nothing. Its homepage stays.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - name: the station's name as it is now.
//   - change: the station's new name, stream URL, genre and country.
//
// Returns:
//   - Station: the station as it is after the change.
//   - error: [ErrBadName], [ErrBadURL], [ErrBadGenre], [ErrBadCountry], [ErrNoStation] for a name
//     no station has, [ErrExists] for a new name another station has, or the write failure.
func Update(ctx context.Context, db *store.Store, name string, change Change) (Station, error) {
	change.Name = strings.TrimSpace(change.Name)
	if change.Name == "" || utf8.RuneCountInString(change.Name) > maxName {
		return Station{}, ErrBadName
	}

	change.URL = strings.TrimSpace(change.URL)

	err := CheckURL(change.URL)
	if err != nil {
		return Station{}, err
	}

	details, err := checkDetails(Details{
		Genre: change.Genre, Country: change.Country, Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false,
	})
	if err != nil {
		return Station{}, err
	}

	name = strings.TrimSpace(name)

	err = db.Write(ctx, func(tx *sql.Tx) error {
		return updateRow(ctx, tx, name, &change, &details)
	})
	if err != nil {
		return Station{}, fmt.Errorf("update station: %w", err)
	}

	return Find(ctx, db, change.Name)
}

// updateRow writes a station's change within a transaction.
//
// Parameters:
//   - ctx: bounds the queries.
//   - tx: the transaction.
//   - name: the station's name as it is now, trimmed.
//   - change: the new name and stream URL, trimmed and checked.
//   - details: the new genre and country, checked.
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
			country = nullif(?, '') WHERE id = ?`, change.Name, change.URL, details.Genre, details.Country, id)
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
