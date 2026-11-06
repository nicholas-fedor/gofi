// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Names names sources as gofi shows them outside the TUI, such as on the desktop: a listed
// source by its own name, such as Navidrome, and any other by [SourceLabel], such as Internet
// radio.
type Names struct {
	// Registry lists the sources.
	Registry *source.Registry
}

// PlaysVideos reports whether a source's tracks are videos, as a YouTube source's are. It tells
// by the kind the key starts with, as [Account.Key] makes it.
//
// Parameters:
//   - key: the source's key, such as youtube:4.
//
// Returns:
//   - bool: whether the source plays videos.
func PlaysVideos(key string) bool {
	return kindOf(key) == KindYouTube
}

// UserPosted reports whether a source's tracks are posted by its users, as YouTube's videos and
// SoundCloud's tracks are. It tells by the kind the key starts with. The user who posted a track
// is the track's artist, and can stand where another source's track names its album.
//
// Parameters:
//   - key: the source's key, such as soundcloud:4.
//
// Returns:
//   - bool: whether users post the source's tracks.
func UserPosted(key string) bool {
	kind := kindOf(key)

	return kind == KindYouTube || kind == KindSoundCloud
}

// SourceLabel returns the display name of a source by its key: Local, Internet radio, or the
// name of the server software or service its key starts with, such as Navidrome for
// subsonic:3.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: the display name, Unknown for no key, or the kind capitalized when it is not known.
func SourceLabel(key string) string {
	switch kind := kindOf(key); kind {
	case source.LocalKey:
		return "Local"
	case source.RadioKey:
		return "Internet radio"
	case "":
		return "Unknown"
	default:
		return serverLabel(kind)
	}
}

// Name returns the display name of the source with key.
//
// Parameters:
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - string: the name.
func (n Names) Name(key string) string {
	if name, ok := n.Registry.Named(key); ok {
		return name
	}

	return SourceLabel(key)
}

// kindOf returns the kind a source's key starts with, the part before its colon.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: the kind, or the whole key when it has no colon.
func kindOf(key string) string {
	kind, _, _ := strings.Cut(key, ":")

	return kind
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
	case KindSubsonic:
		return "Subsonic"
	case KindJellyfin:
		return "Jellyfin"
	case KindPlex:
		return "Plex"
	case KindYouTube:
		return "YouTube"
	case KindSoundCloud:
		return "SoundCloud"
	default:
		return strings.ToUpper(kind[:1]) + kind[1:]
	}
}
