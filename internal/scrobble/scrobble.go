// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// SettingReader reads boolean settings.
type SettingReader interface {
	// Bool returns the value of the boolean setting key.
	Bool(ctx context.Context, key string) (bool, error)
}

// Deps is what the scrobbler reaches the outside world through.
type Deps struct {
	// Store holds the scrobble queue, the linked services and the music servers.
	Store *store.Store
	// Settings holds the scrobble settings, read before each submission.
	Settings SettingReader
	// Secrets opens the credential store. The scrobbler opens it once, when a service first
	// needs a credential, and reads the credentials from it before each submission.
	Secrets func(ctx context.Context) (secrets.Store, error)
	// HTTP sends the requests.
	HTTP *http.Client
	// Connector builds the music servers that hear of plays.
	Connector accounts.Connector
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
	// Source names the track's source, such as local, radio or a server's key like navidrome:3.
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

// The settings that turn each kind of service on and off.
const (
	// keyListenBrainz turns ListenBrainz on and off.
	keyListenBrainz = "scrobble.listenbrainz"
	// keyLastfm turns Last.fm on and off.
	keyLastfm = "scrobble.lastfm"
	// keyServers turns the music servers on and off.
	keyServers = "scrobble.servers"
)

// Log keys.
const (
	// logService names the service a log line is about.
	logService = "service"
	// logPlays counts the plays a log line is about.
	logPlays = "plays"
)
