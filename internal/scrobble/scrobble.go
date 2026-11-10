// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import "time"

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

// The sign-in method of Last.fm and its fields.
const (
	// MethodAPIAccount signs in to Last.fm with the user's own API account.
	MethodAPIAccount = "api-account"
	// FieldAPIKey is the API key of the user's Last.fm API account.
	FieldAPIKey = "api-key"
	// FieldSharedSecret is the shared secret of the user's Last.fm API account.
	FieldSharedSecret = "shared-secret"
)

// The sign-in method of ListenBrainz and its field.
const (
	// MethodToken signs in to ListenBrainz with the user token from listenbrainz.org/settings.
	MethodToken = "user-token"
	// FieldToken is the ListenBrainz user token.
	FieldToken = "token"
)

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
