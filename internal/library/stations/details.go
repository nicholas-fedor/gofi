// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// checkDetails trims the details known of a station and checks them.
//
// Parameters:
//   - details: the details as given.
//
// Returns:
//   - Details: the details trimmed, with the country code and the codec in upper case and the
//     UUID in lower case.
//   - error: [ErrBadGenre], [ErrBadCountry] or [ErrBadDetails].
func checkDetails(details Details) (Details, error) {
	details.Genre = strings.TrimSpace(details.Genre)
	if utf8.RuneCountInString(details.Genre) > maxName {
		return Details{}, ErrBadGenre
	}

	details.Country = strings.ToUpper(strings.TrimSpace(details.Country))

	letters := strings.IndexFunc(details.Country, func(r rune) bool { return r < 'A' || r > 'Z' }) < 0
	if details.Country != "" && (len(details.Country) != countryLength || !letters) {
		return Details{}, fmt.Errorf("%w: %q", ErrBadCountry, details.Country)
	}

	details.Codec = strings.ToUpper(strings.TrimSpace(details.Codec))
	details.Homepage = strings.TrimSpace(details.Homepage)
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
//   - error: [ErrBadDetails] for an overlong codec, a bitrate out of range, a homepage that is
//     not an http or https URL, or an ID that is not a UUID.
func checkListing(details *Details) error {
	switch {
	case utf8.RuneCountInString(details.Codec) > maxName:
		return fmt.Errorf("%w: codec %q", ErrBadDetails, details.Codec)
	case details.Kbps < 0 || details.Kbps > maxKbps:
		return fmt.Errorf("%w: bitrate %d", ErrBadDetails, details.Kbps)
	case details.Homepage != "" && !webAddress(details.Homepage):
		return fmt.Errorf("%w: homepage %q", ErrBadDetails, details.Homepage)
	case details.UUID != "" && !directory.ValidID(details.UUID):
		return fmt.Errorf("%w: station id %q", ErrBadDetails, details.UUID)
	default:
		return nil
	}
}

// variableOf returns what the database records of whether a station's bitrate varies:
//   - true when it does.
//   - false when the codec is known and says it does not.
//   - NULL otherwise, so the stream's report fills it with the codec.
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
	return len(raw) <= maxURL && CheckURL(raw) == nil
}
