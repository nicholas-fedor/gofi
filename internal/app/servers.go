// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// servers returns the connector with the opener of every kind of music server gofi plays from.
//
// Returns:
//   - accounts.Connector: the connector.
func servers() accounts.Connector {
	return accounts.NewConnector(map[string]accounts.Opener{
		accounts.KindSubsonic: subsonic.Open,
		accounts.KindJellyfin: jellyfin.Open,
		accounts.KindPlex:     plex.Open,
	})
}
