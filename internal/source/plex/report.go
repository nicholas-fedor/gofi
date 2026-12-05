// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// plexLookup is the most tracks a search by title looks through for the one a report names.
const plexLookup = 100

// PlayCount returns the user's play count and last play of the track, from the track's own
// metadata.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - track: the track, whose Ref is its rating key, or its file's part key.
//
// Returns:
//   - catalog.PlayCount: the server's count.
//   - error: [source.ErrUnknownTrack] for a track the server does not have or a part key's track
//     that does not turn up by its title, or the call failure.
func (s *server) PlayCount(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error) {
	item, err := s.trackMetadata(ctx, track)
	if err != nil {
		return catalog.PlayCount{}, err
	}

	return catalog.PlayCount{Last: item.LastViewed(), Count: item.ViewCount}, nil
}

// ReportPlaying shows the track as playing now on the server, through a timeline report.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's rating key, or its file's part key.
//
// Returns:
//   - error: [source.ErrUnknownTrack] when a part key's track does not turn up by its title, or the
//     call failure.
func (s *server) ReportPlaying(ctx context.Context, play *source.Play) error {
	return s.timeline(ctx, play, pms.TimelinePlaying)
}

// ReportPlayed marks the track played once more, which adds one to its play count. Plex records
// the play at the time of the call.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's rating key, or its file's part key.
//
// Returns:
//   - error: [source.ErrUnknownTrack] when a part key's track does not turn up by its title, or the
//     call failure.
func (s *server) ReportPlayed(ctx context.Context, play *source.Play) error {
	key, err := s.trackKey(ctx, play.Ref, play.Title)
	if err != nil {
		return err
	}

	_, err = withRefresh(ctx, s, func(server *pms.MediaServer) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Scrobble(callCtx, key)
	})

	return source.UnknownTrack(err, pms.ErrNotFound)
}

// ReportStopped clears the track from playing now on the server, through a timeline report.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play, whose Ref is the track's rating key, or its file's part key.
//
// Returns:
//   - error: [source.ErrUnknownTrack] when a part key's track does not turn up by its title, or the
//     call failure.
func (s *server) ReportStopped(ctx context.Context, play *source.Play) error {
	return s.timeline(ctx, play, pms.TimelineStopped)
}

// timeline sends a timeline report for the play's track.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - play: the play.
//   - state: the timeline state.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) timeline(ctx context.Context, play *source.Play, state string) error {
	key, err := s.trackKey(ctx, play.Ref, play.Title)
	if err != nil {
		return err
	}

	_, err = withRefresh(ctx, s, func(server *pms.MediaServer) (struct{}, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return struct{}{}, server.Timeline(callCtx, key, state, play.Length)
	})

	return source.UnknownTrack(err, pms.ErrNotFound)
}

// trackMetadata returns a track's own metadata, which lists the streams of its files.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - track: the track, whose Ref is its rating key, or its file's part key.
//
// Returns:
//   - pms.Metadata: the track's metadata.
//   - error: [source.ErrUnknownTrack] for a track the server does not have or a part key's track
//     that does not turn up by its title, or the call failure.
func (s *server) trackMetadata(ctx context.Context, track *catalog.Track) (pms.Metadata, error) {
	key, err := s.trackKey(ctx, track.Ref, track.Title)
	if err != nil {
		return pms.Metadata{}, err
	}

	items, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Metadata(callCtx, []string{key})
	})
	if err != nil {
		return pms.Metadata{}, err
	}

	if len(items) == 0 {
		return pms.Metadata{}, fmt.Errorf("%w: %s", source.ErrUnknownTrack, track.Title)
	}

	return items[0], nil
}

// trackKey returns the rating key of a track. A track's Ref is its rating key, as Plex tracks are
// listed. A Ref saved as the file's part key, as they were listed before, names no track Plex can
// look up. So that track is found by its file among the tracks a search for its title turns up,
// and its key is kept for the rest of the run.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - ref: the track's Ref.
//   - title: the track's title, which a part key's track is searched for by.
//
// Returns:
//   - string: the rating key.
//   - error: [source.ErrUnknownTrack] when no track turns up with the file, or the search failure.
func (s *server) trackKey(ctx context.Context, ref, title string) (string, error) {
	if !isPartKey(ref) {
		return ref, nil
	}

	s.mu.Lock()

	key, ok := s.ratingKeys[ref]
	s.mu.Unlock()

	if ok {
		return key, nil
	}

	hubs, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Hub, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Search(callCtx, title, plexLookup)
	})
	if err != nil {
		return "", err
	}

	var tracks []pms.Metadata

	for i := range hubs {
		if hubs[i].Type == pms.ItemTrack {
			tracks = append(tracks, hubs[i].Metadata...)
		}
	}

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return "", err
	}

	for i := range tracks {
		file, found := tracks[i].File()
		if !found || file.Key != ref {
			continue
		}

		s.mu.Lock()

		s.ratingKeys[ref] = string(tracks[i].RatingKey)
		s.mu.Unlock()

		return string(tracks[i].RatingKey), nil
	}

	return "", fmt.Errorf("%w: %s", source.ErrUnknownTrack, title)
}

// Art returns an album's thumbnail or a playlist's poster or composite, as the server stores
// it. It renews the token once if the server refuses it. A playlist's image is the one the last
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
//   - error: [source.ErrNoArt] for an item without an image, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	path, isPlaylist := s.playlistImage(album)

	img, err := withRefresh(ctx, s, func(server *pms.MediaServer) (httpx.Image, error) {
		if isPlaylist {
			return server.Image(ctx, path)
		}

		return server.Thumb(ctx, album)
	})

	return source.Cover(img, err, pms.ErrNotFound)
}
