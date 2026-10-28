// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
)

// Keeper changes what the instance keeps besides its settings, for the source, radio and library
// methods: which sources a search asks, the radio stations, and the index of the music folders.
// The instance shows each change at once. Nothing it takes or returns holds a credential.
type Keeper interface {
	SourcePicker
	StationKeeper
	LibraryScanner
}

// Keepers is the [Keeper] of an instance whose sources in search, stations and index each have
// their own keeper.
type Keepers struct {
	SourcePicker
	StationKeeper
	LibraryScanner
}

// The keepers together make the changes the source, radio and library methods ask for.
var _ Keeper = Keepers{SourcePicker: nil, StationKeeper: nil, LibraryScanner: nil}

// keepError turns the failure of a change the keeper makes into its wire form: a name nothing
// has, a name taken, a value the change does not take, or no music folders to scan is the
// client's mistake, and anything else failed in the instance.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure.
//
// Returns:
//   - error: a [CodeInvalidParams] error with the failure's own message, or the wrapped failure.
func keepError(action string, err error) error {
	refusals := []error{
		accounts.ErrNoAccount, stations.ErrExists, stations.ErrNoStation, stations.ErrBadName,
		stations.ErrBadURL, stations.ErrBadGenre, stations.ErrBadCountry, stations.ErrBadDetails, scan.ErrNoFolders,
	}

	for _, refusal := range refusals {
		if errors.Is(err, refusal) {
			return &Error{Message: err.Error(), Code: CodeInvalidParams}
		}
	}

	return fmt.Errorf("%s: %w", action, err)
}
