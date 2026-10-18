// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
)

// sourceLabel is the display name of a source.
//
// Parameters:
//   - source: the source name.
//
// Returns:
//   - string: the display name, or the name capitalized when the source is not known.
func sourceLabel(source string) string {
	// Remote sources are keyed as the server software and the source ID, such as navidrome:3.
	source, _, _ = strings.Cut(source, ":")

	switch source {
	case "local":
		return "Local"
	case "radio":
		return "Internet radio"
	case "":
		return "Unknown"
	default:
		return serverLabel(source)
	}
}

// serverLabel is the display name of a kind of server or service, such as SoundCloud, whose
// capitals the kind's key does not hold.
//
// Parameters:
//   - kind: the kind, such as navidrome or soundcloud.
//
// Returns:
//   - string: the display name, or the kind capitalized when it is not known.
func serverLabel(kind string) string {
	switch kind {
	case "navidrome":
		return "Navidrome"
	case "subsonic":
		return "Subsonic"
	case "jellyfin":
		return "Jellyfin"
	case "plex":
		return "Plex"
	case accounts.KindYouTube:
		return "YouTube"
	case accounts.KindSoundCloud:
		return soundcloud.Name
	default:
		return strings.ToUpper(kind[:1]) + kind[1:]
	}
}

// unlistedStatus returns the status of a source the sidebar does not list, such as internet
// radio.
//
// Parameters:
//   - source: the source name.
//
// Returns:
//   - Status: [accounts.StatusConnected] for internet radio, whose station plays, so it is reachable,
//     and [accounts.StatusUnchecked] for any other source.
func unlistedStatus(source string) accounts.Status {
	if source == sources.RadioKey {
		return accounts.StatusConnected
	}

	return accounts.StatusUnchecked
}

// sidebarName names a source as the sidebar lists it, without its host, or by its kind for a
// source the sidebar does not list, such as Podcast.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - key: the key of the source.
//
// Returns:
//   - string: the name.
func sidebarName(lineup []menuEntry, key string) string {
	for i := range lineup {
		if lineup[i].key == key {
			return lineup[i].name
		}
	}

	return sourceLabel(key)
}
