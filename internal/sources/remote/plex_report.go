// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
)

// plexLookup is the most tracks a search by title looks through for the one a report names.
const plexLookup = 100

// ReportPlaying shows the track as playing now on the server, through a timeline report.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's part key.
//
// Returns:
//   - error: [sources.ErrUnknownTrack] when no track with that file turns up by its title, or the call
//     failure.
func (s *plexServer) ReportPlaying(ctx context.Context, play *sources.Play) error {
	return s.timeline(ctx, play, plex.TimelinePlaying)
}

// ReportPlayed marks the track played once more, which adds one to its play count. Plex records
// the play at the time of the call.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's part key.
//
// Returns:
//   - error: [sources.ErrUnknownTrack] when no track with that file turns up by its title, or the call
//     failure.
func (s *plexServer) ReportPlayed(ctx context.Context, play *sources.Play) error {
	key, err := s.trackKey(ctx, play)
	if err != nil {
		return err
	}

	_, err = plex.WithRefresh(ctx, s, func(server *plex.Server) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Scrobble(callCtx, key)
	})

	return unknownTrack(err, plex.ErrNotFound)
}

// ReportStopped clears the track from playing now on the server, through a timeline report.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's part key.
//
// Returns:
//   - error: [sources.ErrUnknownTrack] when no track with that file turns up by its title, or the call
//     failure.
func (s *plexServer) ReportStopped(ctx context.Context, play *sources.Play) error {
	return s.timeline(ctx, play, plex.TimelineStopped)
}

// timeline sends a timeline report for the play's track.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play.
//   - state: the timeline state.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *plexServer) timeline(ctx context.Context, play *sources.Play, state string) error {
	key, err := s.trackKey(ctx, play)
	if err != nil {
		return err
	}

	_, err = plex.WithRefresh(ctx, s, func(server *plex.Server) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Timeline(callCtx, key, state, play.Length)
	})

	return unknownTrack(err, plex.ErrNotFound)
}

// trackKey returns the rating key of the play's track. A track's Ref is its file's part key,
// which Plex cannot look a track up by, so the track is found among the tracks a search for its
// title turns up, by its file. The key is kept for the rest of the run.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play.
//
// Returns:
//   - string: the rating key.
//   - error: [sources.ErrUnknownTrack] when no track turns up with the file, or the search failure.
func (s *plexServer) trackKey(ctx context.Context, play *sources.Play) (string, error) {
	s.mu.Lock()

	key, ok := s.ratingKeys[play.Ref]
	s.mu.Unlock()

	if ok {
		return key, nil
	}

	hubs, err := plex.WithRefresh(ctx, s, func(server *plex.Server) ([]plex.Hub, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Search(callCtx, play.Title, plexLookup)
	})
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	var tracks []plex.Metadata

	for i := range hubs {
		if hubs[i].Type == plex.ItemTrack {
			tracks = append(tracks, hubs[i].Metadata...)
		}
	}

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return "", err
	}

	for i := range tracks {
		file, found := tracks[i].File()
		if !found || file.Key != play.Ref {
			continue
		}

		s.mu.Lock()

		s.ratingKeys[play.Ref] = string(tracks[i].RatingKey)
		s.mu.Unlock()

		return string(tracks[i].RatingKey), nil
	}

	return "", fmt.Errorf("%w: %s", sources.ErrUnknownTrack, play.Title)
}
