// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// servers returns the connector with the opener of every kind of music server gofi plays from. A
// Jellyfin server sends the formats ffmpeg decodes as they are while ffmpeg is installed.
//
// Parameters:
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - accounts.Connector: the connector.
func servers(ff *ffmpeg.Decoder) accounts.Connector {
	openJellyfin := jellyfin.Open
	if ff != nil {
		openJellyfin = jellyfin.OpenWithFFmpeg
	}

	return accounts.NewConnector(map[string]accounts.Opener{
		accounts.KindSubsonic: subsonic.Open,
		accounts.KindJellyfin: openJellyfin,
		accounts.KindPlex:     plex.Open,
	})
}

// kinds returns the kind of each source the manager signs in to.
//
// Parameters:
//   - tv: plex.tv's address, or "" for [plex.DefaultTV].
//
// Returns:
//   - map[string]accounts.Kind: the kinds, by kind.
func kinds(tv string) map[string]accounts.Kind {
	return map[string]accounts.Kind{
		accounts.KindSubsonic: subsonic.Kind{}, accounts.KindJellyfin: jellyfin.Kind{Poll: accounts.SignInPoll},
		accounts.KindPlex: plex.Kind{TV: cmp.Or(tv, plex.DefaultTV), Poll: accounts.SignInPoll},
	}
}
