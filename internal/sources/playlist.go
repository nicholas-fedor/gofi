// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"time"
)

// Playlist is a playlist a source lists, such as a YouTube playlist or mix.
type Playlist struct {
	// Source is the key of the source that lists the playlist, such as "youtube:4".
	Source string
	// Ref identifies the playlist within its source, for [PlaylistBrowser.PlaylistTracks] and
	// [ArtFetcher.Art]. It is opaque and never carries credentials.
	Ref string
	// Title is the playlist name.
	Title string
	// Owner is who made the playlist, such as a channel, or "" when unknown.
	Owner string
	// Count is how many tracks the playlist holds, or 0 when unknown.
	Count int
	// Duration is the total length of the playlist's tracks, or 0 when unknown.
	Duration time.Duration
}

// PlaylistBrowser lists a source's playlists and their tracks live. A source organized around
// playlists rather than albums, such as YouTube, implements it beside its [Browser]. Callers
// reach it on the source itself, never through a wrapper such as a listing cache, so no wrapper
// has to mirror it.
//
//nolint:iface // PlaylistBrowser is a plug-in contract. Its implementers and consumers live in other packages.
type PlaylistBrowser interface {
	// Playlists returns one page of the playlists the source keeps for the user. A page shorter
	// than q.Limit ends the listing, and an offset at or past the end returns an empty page. A
	// source with no account to list playlists for returns an empty page.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Playlist]: the playlists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the playlists.
	Playlists(ctx context.Context, q ListQuery) (Page[Playlist], error)
	// PlaylistTracks returns the playable tracks of the playlist whose Ref is playlist, in
	// playlist order. Tracks the source cannot open are left out.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - playlist: the Ref of the playlist.
	//
	// Returns:
	//   - []Track: the tracks.
	//   - error: the failure to list the tracks.
	PlaylistTracks(ctx context.Context, playlist string) ([]Track, error)
}
