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
	// Report receives each of the scrobbler's reports without waiting, or is nil for a scrobbler
	// nothing shows.
	Report func(Report)
	// Services are the scrobbling services the user may link, as [Builtin] lists them.
	Services Services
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

// Service labels, as the user reads them.
const (
	// listenBrainzLabel labels ListenBrainz.
	listenBrainzLabel = "ListenBrainz"
	// lastfmLabel labels Last.fm.
	lastfmLabel = "Last.fm"
)

// Log keys.
const (
	// logService names the service a log line is about.
	logService = "service"
	// logPlays counts the plays a log line is about.
	logPlays = "plays"
)

// service returns the scrobbling service with a name.
//
// Parameters:
//   - name: the service's name.
//
// Returns:
//   - Service: the service.
//   - bool: whether a service has the name. A music server's source key names none.
//
//nolint:ireturn // Each service has its own type.
func (d *Deps) service(name string) (Service, bool) {
	service, err := d.Services.Named(name)

	return service, err == nil
}

// setting returns the setting that turns a service's submissions on and off.
//
// Parameters:
//   - name: the service's name, or a music server's source key.
//
// Returns:
//   - settings.Key[bool]: the service's setting, or the music servers' for a source key.
func (d *Deps) setting(name string) settings.Key[bool] {
	service, ok := d.service(name)
	if !ok {
		return settings.ScrobbleServers
	}

	return service.Setting()
}

// taking returns the names of the scrobbling services that take a track's plays, in the order
// of [Deps.Services].
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []string: the services' names.
func (d *Deps) taking(track *Track) []string {
	var names []string

	for _, service := range d.Services {
		if service.Takes(track) {
			names = append(names, service.Name())
		}
	}

	return names
}

// targets returns the services that take a track's plays: the scrobbling services that take it,
// then the track's own music server.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - []string: the services' names and the server's source key.
func (d *Deps) targets(track *Track) []string {
	names := d.taking(track)

	if isServer(track.Source) && track.Ref != "" {
		names = append(names, track.Source)
	}

	return names
}

// LabelOf names a scrobbling service as the user reads it, as the service's own Label does.
//
// Parameters:
//   - name: the service's name, such as [Lastfm].
//
// Returns:
//   - string: the label, such as Last.fm, or the name itself for a service gofi does not know.
func LabelOf(name string) string {
	switch name {
	case ListenBrainz:
		return listenBrainzLabel
	case Lastfm:
		return lastfmLabel
	default:
		return name
	}
}
