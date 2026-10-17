// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Names gofi keeps for its own sources, so no account may take them, in any case. The source
// commands address those sources by their keys.
const (
	// LocalName is the name the source commands give the local music folders.
	LocalName = sources.LocalKey
	// PlaylistsName is the name gofi's own playlists go by as a source.
	PlaylistsName = sources.PlaylistsKey
)

// ErrReservedName is returned for [LocalName], which means the local music folders, and for
// [PlaylistsName], which means gofi's own playlists.
var ErrReservedName = errors.New("the names local and gofi are kept for gofi's own sources")

// sourceName is the form of a source name.
var sourceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// CheckName refuses a name no source may take, so a command can refuse it before it asks for
// anything.
//
// Parameters:
//   - name: the source name.
//
// Returns:
//   - error: [ErrBadName] for a name outside the allowed form, [ErrReservedName] for
//     [LocalName] or [PlaylistsName] in any case, or nil.
func CheckName(name string) error {
	if !sourceName.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrBadName, name)
	}

	if strings.EqualFold(name, LocalName) || strings.EqualFold(name, PlaylistsName) {
		return fmt.Errorf("%w: %q", ErrReservedName, name)
	}

	return nil
}

// Key names the account's source in queue items and the interface, such as "navidrome:3": the
// server software recorded when the account was added, or its kind when the server did not say,
// then a colon and the account's ID. Only adding an account records the software, and account
// IDs are never reused, so a key stays the same while the account exists and never names
// another account.
//
// Returns:
//   - string: the key.
func (a *Account) Key() string {
	label := a.Server
	if label == "" {
		label = a.Kind
	}

	return label + ":" + strconv.FormatInt(a.ID, 10)
}
