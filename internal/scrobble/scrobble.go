// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Players looks up the player of a source by its key, as the source registry does.
type Players interface {
	// Lookup returns the player registered under key.
	Lookup(key string) (source.Player, error)
}

// Deps is what the scrobbler reaches the outside world through.
type Deps struct {
	// Store holds the scrobble queue, the linked services and the music servers.
	Store *store.Store
	// Settings holds the scrobble settings, read before each submission.
	Settings settings.Reader
	// Secrets holds the credential store of the running gofi. The scrobbler reads the
	// credentials from the store it holds before each submission, so a store the TUI unlocks
	// or switches to reaches the scrobbler too.
	Secrets *secrets.Holder
	// HTTP sends the requests.
	HTTP *http.Client
	// Players holds the player of each source, whose reporter tells its music server of plays.
	Players Players
	// Log receives the failures.
	Log *zerolog.Logger
	// Feed receives the scrobbler's reports, or is nil for a scrobbler nothing shows.
	Feed *Feed
	// Endpoints names the services' API roots, usually [DefaultEndpoints].
	Endpoints Endpoints
}

// Endpoints names the API roots of the scrobbling services.
type Endpoints struct {
	// ListenBrainz is the ListenBrainz API root.
	ListenBrainz string
	// Lastfm is the Last.fm API root.
	Lastfm string
}

// Track is what a play reports of its track.
type Track struct {
	// Source names the track's source, such as local, radio or a server's key like subsonic:3.
	Source string
	// Ref identifies the track within its source.
	Ref string
	// Artist is the track artist, or "" when unknown.
	Artist string
	// Title is the track title.
	Title string
	// Album is the album, or "" when unknown.
	Album string
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
	// Radio reports whether the play is a title on a live radio stream.
	Radio bool
}

// Service names, as the queue and the links name them.
const (
	// ListenBrainz names ListenBrainz.
	ListenBrainz = "listenbrainz"
	// Lastfm names Last.fm.
	Lastfm = "lastfm"
	// Servers names the music servers together, as the status reports them.
	Servers = "servers"
)

// Log keys.
const (
	// logService names the service a log line is about.
	logService = "service"
	// logPlays counts the plays a log line is about.
	logPlays = "plays"
)

// Setting returns the setting that turns a service's submissions on and off.
//
// Parameters:
//   - service: [ListenBrainz], [Lastfm] or [Servers].
//
// Returns:
//   - settings.Key[bool]: the setting, which is the servers' for any other name.
func Setting(service string) settings.Key[bool] {
	switch service {
	case ListenBrainz:
		return settings.ListenBrainz
	case Lastfm:
		return settings.Lastfm
	default:
		return settings.ScrobbleServers
	}
}
