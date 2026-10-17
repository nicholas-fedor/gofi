// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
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
func (s *server) ReportPlaying(ctx context.Context, play *sources.Play) error {
	return s.timeline(ctx, play, TimelinePlaying)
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
func (s *server) ReportPlayed(ctx context.Context, play *sources.Play) error {
	key, err := s.trackKey(ctx, play)
	if err != nil {
		return err
	}

	_, err = WithRefresh(ctx, s, func(server *MediaServer) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Scrobble(callCtx, key)
	})

	return unknownTrack(err)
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
func (s *server) ReportStopped(ctx context.Context, play *sources.Play) error {
	return s.timeline(ctx, play, TimelineStopped)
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
func (s *server) timeline(ctx context.Context, play *sources.Play, state string) error {
	key, err := s.trackKey(ctx, play)
	if err != nil {
		return err
	}

	_, err = WithRefresh(ctx, s, func(server *MediaServer) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Timeline(callCtx, key, state, play.Length)
	})

	return unknownTrack(err)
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
func (s *server) trackKey(ctx context.Context, play *sources.Play) (string, error) {
	s.mu.Lock()

	key, ok := s.ratingKeys[play.Ref]
	s.mu.Unlock()

	if ok {
		return key, nil
	}

	hubs, err := WithRefresh(ctx, s, func(server *MediaServer) ([]Hub, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Search(callCtx, play.Title, plexLookup)
	})
	if err != nil {
		return "", err
	}

	var tracks []Metadata

	for i := range hubs {
		if hubs[i].Type == ItemTrack {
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

// Art returns an album's thumbnail, or a playlist's poster or composite, as the server stores
// it, renewing the token once if the server refuses it. A playlist's image is the one the last
// playlist listing named, and a playlist not listed yet is asked for its own thumbnail. The
// token goes in the X-Plex-Token header only.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's or the playlist's rating key.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an item without an image, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	path, isPlaylist := s.playlistImage(album)

	return cover(WithRefresh(ctx, s, func(server *MediaServer) (httpx.Image, error) {
		if isPlaylist {
			return server.Image(ctx, path)
		}

		return server.Thumb(ctx, album)
	}))
}

// cover turns a cover art download into the cover a source returns, telling an album without
// one apart from a failure.
//
// Parameters:
//   - img: the download.
//   - err: the download's failure, or nil.
//
// Returns:
//   - [io.ReadCloser]: the image, or nil on failure.
//   - string: the media type the server sent.
//   - error: err, also matching [sources.ErrNoArt] when Plex has no image or sent an empty one.
func cover(img httpx.Image, err error) (io.ReadCloser, string, error) {
	switch {
	case err == nil:
		return io.NopCloser(bytes.NewReader(img.Data)), img.Type, nil
	case errors.Is(err, ErrNotFound) || errors.Is(err, httpx.ErrEmptyImage):
		return nil, "", fmt.Errorf("%w: %w", sources.ErrNoArt, err)
	default:
		return nil, "", err
	}
}

// unknownTrack marks a play report the server refused because it does not have the song, so the
// report is not tried again.
//
// Parameters:
//   - err: the report's failure, or nil.
//
// Returns:
//   - error: err, wrapped with [sources.ErrUnknownTrack] when Plex has no such track.
func unknownTrack(err error) error {
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: %w", sources.ErrUnknownTrack, err)
	}

	return err
}
